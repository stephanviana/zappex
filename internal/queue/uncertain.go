package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"flashflow/internal/security"
)

// UncertainReview describes evidence from this attempt only. An absent
// checkpoint cannot establish whether a request reached Flow.
type UncertainReview struct {
	ProjectID     string `json:"projectId"`
	AttemptID     string `json:"attemptId"`
	ImageID       string `json:"imageId,omitempty"`
	OperationID   string `json:"operationId,omitempty"`
	VideoID       string `json:"videoId,omitempty"`
	CanRecover    bool   `json:"canRecover"`
	HasReceipt    bool   `json:"hasReceipt"`
	RecoveryID    string `json:"recoveryId,omitempty"`
	RecoveryState string `json:"recoveryState,omitempty"`
	step          string
}

func (q *QueueDatabase) reviewAttempt(ctx context.Context, task TaskRecord) (*UncertainReview, error) {
	r := &UncertainReview{}
	if task.Input.Flow != nil {
		r.ProjectID = task.Input.Flow.ProjectID
	}
	err := q.DB().QueryRowContext(ctx, "SELECT id FROM queue_attempts WHERE task_id=? AND number=?", task.ID, task.AttemptCount).Scan(&r.AttemptID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	cps, err := q.ListCheckpoints(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	for _, cp := range cps {
		if cp.AttemptID != r.AttemptID {
			continue
		}
		var body QueueCheckpointMessage
		if json.Unmarshal([]byte(cp.Payload), &body) != nil || body.Stage != cp.Stage || body.TaskID != task.ID || body.AttemptID != r.AttemptID {
			return nil, security.Conflict("O recibo não corresponde à tentativa atual.")
		}
		r.step = cp.Stage
		switch cp.Stage {
		case "image_generated", "image_reused":
			r.ImageID = body.MediaID
		case "video_submitted":
			r.OperationID = body.OperationID
		case "video_ready":
			r.VideoID = body.MediaID
		}
		if confirmsSubmission(cp.Stage) {
			r.HasReceipt = true
		}
	}
	err = q.DB().QueryRowContext(ctx, `SELECT id,state FROM queue_download_recoveries
 WHERE task_id=? AND attempt_id=? AND task_revision=? AND state IN ('authorized','claimed')`, task.ID, r.AttemptID, task.Revision).Scan(&r.RecoveryID, &r.RecoveryState)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	r.CanRecover = r.ProjectID != "" && r.ImageID != "" && r.OperationID != "" && r.RecoveryState != "claimed"
	return r, nil
}

func confirmsSubmission(stage string) bool {
	switch stage {
	case "image_generated", "video_submitted", "video_ready", "download_started":
		return true
	}
	return false
}

func resolveUncertain(ctx context.Context, tx *sql.Tx, task TaskRecord, outcome string, nowMs int64) error {
	if outcome == "not_submitted" {
		rows, err := tx.QueryContext(ctx, `SELECT c.stage FROM queue_checkpoints c JOIN queue_attempts a ON a.id=c.attempt_id
    WHERE c.task_id=? AND a.task_id=? AND a.number=?`, task.ID, task.ID, task.AttemptCount)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var stage string
			if err := rows.Scan(&stage); err != nil {
				return err
			}
			if confirmsSubmission(stage) {
				return security.Conflict("Há recibo de geração nesta tentativa. Confira o projeto antes de resolver.")
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	// A later claim or completion must not act on a resolved revision.
	if _, err := tx.ExecContext(ctx, `UPDATE queue_download_recoveries SET state='failed',finished_at=?,error_code='operator_resolved'
  WHERE task_id=? AND task_revision=? AND state IN ('authorized','claimed')`, nowMs, task.ID, task.Revision); err != nil {
		return err
	}
	return stopForReview(ctx, tx, task.ClientID)
}

func stopForReview(ctx context.Context, tx *sql.Tx, clientID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE queue_controls SET running=0,operator_paused=1 WHERE client_id=?", clientID)
	return err
}

// A closed dispatch cannot create a project again. Keep its original batch
// and creation attempt intact for diagnostics.
type ProjectReview struct {
	Name       string `json:"name"`
	BatchID    string `json:"batchId"`
	OrderID    string `json:"orderId,omitempty"`
	DispatchID string `json:"dispatchId,omitempty"`
}

func pendingProjects(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, clientID string) ([]ProjectReview, error) {
	rows, err := q.QueryContext(ctx, `SELECT b.name,b.id,COALESCE(d.order_id,''),COALESCE(d.dispatch_id,'')
 FROM flow_batches b LEFT JOIN order_dispatches d ON d.batch_id=b.id
 LEFT JOIN dispatch_closures x ON x.dispatch_id=d.dispatch_id
 WHERE b.client_id=? AND b.status='uncertain' AND x.dispatch_id IS NULL ORDER BY b.created_at`, clientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []ProjectReview
	for rows.Next() {
		var item ProjectReview
		if err := rows.Scan(&item.Name, &item.BatchID, &item.OrderID, &item.DispatchID); err != nil {
			return nil, err
		}
		projects = append(projects, item)
	}
	return projects, rows.Err()
}
