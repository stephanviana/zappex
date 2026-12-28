package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"flashflow/internal/batches"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

// QueueMutations handles atomic queue writes, checkpoints, progress, control, and retries.
type QueueMutations struct {
	q *QueueDatabase
}

// NewQueueMutations creates a QueueMutations coordinator.
func NewQueueMutations(q *QueueDatabase) *QueueMutations {
	return &QueueMutations{q: q}
}

// EnqueueApproved validates and enqueues an ApprovedImport idempotently by (clientId, requestId).
func (m *QueueMutations) EnqueueApproved(ctx context.Context, clientID, requestID string, tasks []TaskInput, nowMs int64) ([]TaskSummary, error) {
	if _, err := uuid.Parse(requestID); err != nil {
		return nil, security.BadRequest("requestId inválido.")
	}
	if len(tasks) == 0 || len(tasks) > 20 {
		return nil, security.BadRequest("A fila aceita de 1 a 20 takes por lote.")
	}
	bodyHash, err := HashJSON(tasks)
	if err != nil {
		return nil, err
	}
	if err := ValidateBatchImageLinks(ctx, m.q, clientID, tasks); err != nil {
		return nil, err
	}

	tx, err := m.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevHash, prevIDs string
	err = tx.QueryRowContext(ctx,
		`SELECT body_hash, task_ids FROM queue_requests WHERE client_id=? AND request_id=?`,
		clientID, requestID,
	).Scan(&prevHash, &prevIDs)
	if err == nil {
		if prevHash != bodyHash {
			return nil, security.Conflict("requestId já utilizado com conteúdo diferente.")
		}
		var ids []string
		_ = json.Unmarshal([]byte(prevIDs), &ids)
		_ = tx.Commit()
		return NewQueueRepository(m.q).SummariesByIDs(ctx, ids)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	var batchIDsChecked = make(map[string]struct{})
	taskIDs := make([]string, 0, len(tasks))
	for _, t := range tasks {
		if t.Executor != "google-flow" || t.Flow == nil || t.MaxAttempts != 1 {
			return nil, security.BadRequest("Take inválido para executor google-flow.")
		}
		if t.Flow.BatchID != "" {
			if _, ok := batchIDsChecked[t.Flow.BatchID]; !ok {
				if err := batches.AssertBatchDispatchOpen(ctx, tx, t.Flow.BatchID); err != nil {
					return nil, err
				}
				batchIDsChecked[t.Flow.BatchID] = struct{}{}
			}
		}

		var existingID string
		kErr := tx.QueryRowContext(ctx, `SELECT id FROM queue_tasks WHERE client_id=? AND task_key=?`, clientID, t.TaskKey).Scan(&existingID)
		if kErr == nil {
			taskIDs = append(taskIDs, existingID)
			continue
		}
		if !errors.Is(kErr, sql.ErrNoRows) {
			return nil, kErr
		}

		taskID := uuid.NewString()
		rawInput, err := batches.MarshalCompact(t)
		if err != nil {
			return nil, err
		}
		inputHash, err := HashJSON(t)
		if err != nil {
			return nil, err
		}
		var batchArg any
		if t.Flow.BatchID != "" {
			batchArg = t.Flow.BatchID
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO queue_tasks
			 (id, client_id, task_key, batch_id, input, input_hash, state, attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at, safe_to_retry)
			 VALUES (?, ?, ?, ?, ?, ?, 'queued', 0, ?, 0, ?, ?, ?, 0)`,
			taskID, clientID, t.TaskKey, batchArg, string(rawInput), inputHash, t.MaxAttempts, nowMs, nowMs, nowMs,
		); err != nil {
			return nil, err
		}
		if err := AppendEventTx(ctx, tx, taskID, "queued", nowMs, "", "enqueued", ""); err != nil {
			return nil, err
		}
		taskIDs = append(taskIDs, taskID)
	}

	rawIDs, err := batches.MarshalCompact(taskIDs)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO queue_requests (client_id, request_id, body_hash, task_ids) VALUES (?, ?, ?, ?)`,
		clientID, requestID, bodyHash, string(rawIDs),
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return NewQueueRepository(m.q).SummariesByIDs(ctx, taskIDs)
}

// Control starts or pauses queue execution for clientID.
// When operator=true ('pause' / 'resume' explicit by user), updates operator_paused accordingly.
func (m *QueueMutations) Control(ctx context.Context, clientID, action string, operator bool) (bool, error) {
	tx, err := m.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO queue_controls (client_id, running, operator_paused) VALUES (?, 0, 0)`,
		clientID,
	); err != nil {
		return false, err
	}

	var curRun, curOpPaused int
	if err := tx.QueryRowContext(ctx, `SELECT running, operator_paused FROM queue_controls WHERE client_id=?`, clientID).Scan(&curRun, &curOpPaused); err != nil {
		return false, err
	}

	switch action {
	case "pause":
		opPaused := curOpPaused
		if operator {
			opPaused = 1
		}
		if _, err := tx.ExecContext(ctx, `UPDATE queue_controls SET running=0, operator_paused=? WHERE client_id=?`, opPaused, clientID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	case "start":
		if !operator && curOpPaused == 1 {
			_ = tx.Commit()
			return curRun == 1, nil
		}
		var uncertCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_tasks WHERE client_id=? AND state='uncertain'`, clientID).Scan(&uncertCount); err != nil {
			return false, err
		}
		if uncertCount > 0 {
			return false, security.Conflict("Há takes incertos pendentes de revisão antes de iniciar a fila.")
		}
		projects, err := pendingProjects(ctx, tx, clientID)
		if err != nil {
			return false, err
		}
		if len(projects) > 0 {
			return false, security.Conflict("Há criação de projeto incerta aguardando revisão.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE queue_controls SET running=1, operator_paused=0 WHERE client_id=?`, clientID); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, security.BadRequest("Ação de controle da fila inválida.")
	}
}

// RecordCheckpoint persists an idempotent checkpoint from flow-mcp.
func (m *QueueMutations) RecordCheckpoint(ctx context.Context, clientID, connectionID string, cp QueueCheckpointMessage, nowMs int64) error {
	tx, err := m.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var owner, activeAttempt, state string
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, COALESCE(active_attempt_id, ''), state FROM queue_tasks WHERE id=? AND connection_id=?`,
		cp.TaskID, connectionID,
	).Scan(&owner, &activeAttempt, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return security.NotFound("Take não encontrado.")
	}
	if err != nil {
		return err
	}
	if connectionID == "" || activeAttempt == "" || owner != clientID || activeAttempt != cp.AttemptID {
		return security.Conflict("Tentativa inativa para checkpoint.")
	}
	rawPayload, err := json.Marshal(cp)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO queue_checkpoints (task_id, attempt_id, stage, at, payload) VALUES (?, ?, ?, ?, ?)`,
		cp.TaskID, cp.AttemptID, cp.Stage, nowMs, string(rawPayload),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// ApplyProgress transitions an active task based on queue-progress updates from flow-mcp.
func (m *QueueMutations) ApplyProgress(ctx context.Context, clientID, connectionID string, msg QueueProgressMessage, nowMs int64) error {
	tx, err := m.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var owner, state, activeAttempt, taskKey string
	var batchID sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, state, COALESCE(active_attempt_id, ''), task_key, batch_id FROM queue_tasks WHERE id=? AND connection_id=?`,
		msg.TaskID, connectionID,
	).Scan(&owner, &state, &activeAttempt, &taskKey, &batchID)
	if errors.Is(err, sql.ErrNoRows) {
		return security.NotFound("Take não encontrado.")
	}
	if err != nil {
		return err
	}
	if connectionID == "" || activeAttempt == "" || owner != clientID || activeAttempt != msg.AttemptID {
		return security.Conflict("Tentativa inativa para progresso.")
	}

	switch msg.State {
	case "submitted", "generating", "download_pending":
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks SET state=?, generation_id=COALESCE(NULLIF(?, ''), generation_id), updated_at=?, revision=revision+1 WHERE id=?`,
			msg.State, msg.GenerationID, nowMs, msg.TaskID,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_attempts SET state=?, generation_id=COALESCE(NULLIF(?, ''), generation_id) WHERE id=?`,
			msg.State, msg.GenerationID, msg.AttemptID,
		); err != nil {
			return err
		}
		if err := AppendEventTx(ctx, tx, msg.TaskID, msg.State, nowMs, msg.AttemptID, "progress", ""); err != nil {
			return err
		}
	case "completed":
		if state != "download_pending" {
			return security.Conflict("Download ainda não iniciado.")
		}
		if err := validateCompletion(ctx, tx, msg); err != nil {
			return err
		}
		resJSON, err := batches.MarshalCompact(msg.Result)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks
			 SET state='completed', updated_at=?, active_attempt_id=NULL, connection_id=NULL, deadline_at=NULL,
			     generation_id=COALESCE(NULLIF(?, ''), generation_id), result=?, last_error=NULL, revision=revision+1
			 WHERE id=?`,
			nowMs, msg.GenerationID, string(resJSON), msg.TaskID,
		); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_attempts SET state='completed', finished_at=? WHERE id=?`,
			nowMs, msg.AttemptID,
		); err != nil {
			return err
		}
		if err := AppendEventTx(ctx, tx, msg.TaskID, "completed", nowMs, msg.AttemptID, "completed", ""); err != nil {
			return err
		}
		// Enforce mandatory 45s interval before next queued take on this client.
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks SET next_attempt_at=MAX(next_attempt_at, ?) WHERE client_id=? AND state='queued'`,
			nowMs+FlowDownloadIntervalMs, clientID,
		); err != nil {
			return err
		}
	case "failed", "uncertain":
		errJSON := "{}"
		errMsg := ""
		safe := 0
		if msg.Error != nil {
			rawE, _ := batches.MarshalCompact(msg.Error)
			errJSON = string(rawE)
			errMsg = msg.Error.Message
			if msg.Error.NotSubmitted {
				safe = 1
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_attempts SET state=?, finished_at=?, error=? WHERE id=?`,
			msg.State, nowMs, errJSON, msg.AttemptID,
		); err != nil {
			return err
		}

		// Activity warnings require an explicit operator start, including after
		// reconnect. Persist the hold together with the affected attempt.
		activityHold := msg.Error != nil && msg.Error.Code == "flow_unusual_activity"
		if activityHold || msg.State == "uncertain" {
			if err := stopForReview(ctx, tx, clientID); err != nil {
				return err
			}
		}

		// Automatic pre-send retry once in 24h when order auto-retry is enabled and no video/image blocking applies.
		autoRetried := false
		if !activityHold && msg.State == "failed" && safe == 1 && batchID.Valid {
			autoRetried = tryApplyAutoRetryTx(ctx, tx, msg.TaskID, clientID, batchID.String, errJSON, nowMs)
		}
		if !autoRetried {
			if _, err := tx.ExecContext(ctx,
				`UPDATE queue_tasks
				 SET state=?, updated_at=?, active_attempt_id=NULL, connection_id=NULL, deadline_at=NULL,
				     last_error=?, safe_to_retry=?, revision=revision+1
				 WHERE id=?`,
				msg.State, nowMs, errJSON, safe, msg.TaskID,
			); err != nil {
				return err
			}
			if err := AppendEventTx(ctx, tx, msg.TaskID, msg.State, nowMs, msg.AttemptID, msg.State, errMsg); err != nil {
				return err
			}

		}
	default:
		return security.BadRequest("Estado de progresso inválido.")
	}
	return tx.Commit()
}
