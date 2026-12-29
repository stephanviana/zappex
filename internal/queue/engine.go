package queue

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"zappex/internal/batches"
	"zappex/internal/flowtiming"
)

// Transport abstracts WebSocket delivery to an authenticated active flow-browser client.
type Transport interface {
	IsConnected(clientID string) (connectionID string, ok bool)
	SendExecute(clientID, connectionID string, msg FlowExecuteMessage) error
}

// Engine schedules ready queued tasks across connected authorized clients without overlap.
type Engine struct {
	q         *QueueDatabase
	transport Transport
	wakeCh    chan struct{}
	mu        sync.Mutex
}

// NewEngine creates a QueueEngine coordinator.
func NewEngine(q *QueueDatabase, transport Transport) *Engine {
	return &Engine{
		q:         q,
		transport: transport,
		wakeCh:    make(chan struct{}, 1),
	}
}

// Wake notifies the background scheduler loop without blocking callers.
func (e *Engine) Wake() {
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

// Run starts the background queue scheduler loop until ctx is canceled.
func (e *Engine) Run(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		_ = e.Tick(ctx, time.Now().UnixMilli())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-e.wakeCh:
		}
	}
}

// Tick times out expired active tasks and dispatches at most one ready task globally.
func (e *Engine) Tick(ctx context.Context, nowMs int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.expireTimedOutTasks(ctx, nowMs); err != nil {
		return err
	}

	// The minimum also covers recent downloads from before deadline persistence.
	var blocked bool
	if err := e.q.DB().QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM application_metadata WHERE key=? AND CAST(value AS INTEGER)>?)
		 OR EXISTS(SELECT 1 FROM queue_tasks WHERE state IN ('dispatching','submitted','generating','download_pending')
		   OR (state='completed' AND updated_at>?))`, nextDispatchKey, nowMs, nowMs-flowtiming.MinAfterDownload.Milliseconds(),
	).Scan(&blocked); err != nil || blocked {
		return err
	}

	rows, err := e.q.DB().QueryContext(ctx,
		`SELECT q.id, q.client_id
		 FROM queue_tasks q
		 JOIN queue_controls c ON c.client_id = q.client_id
 JOIN queue_task_positions position ON position.id=q.id
		 WHERE q.state = 'queued' AND q.next_attempt_at <= ? AND c.running = 1
		   AND NOT EXISTS (SELECT 1 FROM queue_tasks u WHERE u.client_id = q.client_id AND u.state = 'uncertain')
		 ORDER BY position.position ASC, q.sequence ASC`,
		nowMs,
	)
	if err != nil {
		return err
	}
	var candidates []struct{ id, clientID string }
	for rows.Next() {
		var id, cid string
		if err := rows.Scan(&id, &cid); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, struct{ id, clientID string }{id, cid})
	}
	rows.Close()

	for _, cand := range candidates {
		connID, connected := e.transport.IsConnected(cand.clientID)
		if !connected {
			continue
		}
		dispatched, err := e.tryDispatchTask(ctx, cand.id, cand.clientID, connID, nowMs)
		if err != nil || dispatched {
			return err
		}
	}
	return nil
}

// OnDisconnect marks any in-flight tasks bound to connectionID as 'uncertain'.
func (e *Engine) OnDisconnect(ctx context.Context, connectionID string, nowMs int64) error {
	tx, err := e.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx,
		`SELECT id, client_id, COALESCE(active_attempt_id, '') FROM queue_tasks
		 WHERE connection_id=? AND state IN ('dispatching','submitted','generating','download_pending')`,
		connectionID,
	)
	if err != nil {
		return err
	}
	type rowItem struct{ id, clientID, attemptID string }
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.id, &it.clientID, &it.attemptID); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()

	errPayload, _ := batches.MarshalCompact(QueueError{
		Code:         "connection_lost",
		Message:      "A conexão com o executor foi interrompida durante o take. Revise o projeto antes de prosseguir.",
		Retryable:    false,
		NotSubmitted: false,
	})
	for _, it := range items {
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks
			 SET state='uncertain', updated_at=?, active_attempt_id=NULL, connection_id=NULL, deadline_at=NULL,
			     last_error=?, safe_to_retry=0, revision=revision+1
			 WHERE id=?`,
			nowMs, string(errPayload), it.id,
		); err != nil {
			return err
		}
		if it.attemptID != "" {
			_, _ = tx.ExecContext(ctx,
				`UPDATE queue_attempts SET state='uncertain', finished_at=?, error=? WHERE id=?`,
				nowMs, string(errPayload), it.attemptID,
			)
		}
		if err := stopForReview(ctx, tx, it.clientID); err != nil {
			return err
		}
		_ = AppendEventTx(ctx, tx, it.id, "uncertain", nowMs, it.attemptID, "connection_lost", "WebSocket disconnected")
	}
	return tx.Commit()
}

func (e *Engine) expireTimedOutTasks(ctx context.Context, nowMs int64) error {
	rows, err := e.q.DB().QueryContext(ctx,
		`SELECT id, client_id, COALESCE(active_attempt_id, '') FROM queue_tasks
		 WHERE state IN ('dispatching','submitted','generating','download_pending') AND deadline_at <= ?`,
		nowMs,
	)
	if err != nil {
		return err
	}
	type item struct{ id, clientID, attemptID string }
	var expired []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.clientID, &it.attemptID); err != nil {
			rows.Close()
			return err
		}
		expired = append(expired, it)
	}
	rows.Close()

	if len(expired) == 0 {
		return nil
	}
	errPayload, _ := batches.MarshalCompact(QueueError{
		Code:         "attempt_timeout",
		Message:      "Tempo máximo da tentativa (15 minutos) esgotado sem confirmação final.",
		Retryable:    false,
		NotSubmitted: false,
	})
	tx, err := e.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, it := range expired {
		if _, err := tx.ExecContext(ctx,
			`UPDATE queue_tasks
			 SET state='uncertain', updated_at=?, active_attempt_id=NULL, connection_id=NULL, deadline_at=NULL,
			     last_error=?, safe_to_retry=0, revision=revision+1
			 WHERE id=?`,
			nowMs, string(errPayload), it.id,
		); err != nil {
			return err
		}
		if it.attemptID != "" {
			_, _ = tx.ExecContext(ctx,
				`UPDATE queue_attempts SET state='uncertain', finished_at=?, error=? WHERE id=?`,
				nowMs, string(errPayload), it.attemptID,
			)
		}
		if err := stopForReview(ctx, tx, it.clientID); err != nil {
			return err
		}
		_ = AppendEventTx(ctx, tx, it.id, "uncertain", nowMs, it.attemptID, "timeout", "15 minute deadline expired")
	}
	return tx.Commit()
}

func (e *Engine) tryDispatchTask(ctx context.Context, taskID, clientID, connID string, nowMs int64) (bool, error) {
	task, err := e.q.GetTask(ctx, taskID)
	if err != nil || task.Input.Flow == nil {
		return false, err
	}
	if task.BatchID != "" {
		if err := batches.AssertBatchDispatchOpen(ctx, e.q.DB(), task.BatchID); err != nil {
			return false, nil
		}
	}

	nextAttempt := task.AttemptCount + 1
	srcImg, srcErr := ResolveDispatchSourceImage(ctx, e.q, task, nextAttempt)
	if srcErr != nil {
		// Pause cleanly instead of silently failing/generating a fallback image.
		errPayload, _ := batches.MarshalCompact(QueueError{
			Code:         "source_image_missing",
			Message:      srcErr.Error(),
			Retryable:    false,
			NotSubmitted: true,
		})
		tx, err := e.q.DB().BeginTx(ctx, nil)
		if err == nil {
			_, _ = tx.ExecContext(ctx,
				`UPDATE queue_tasks SET state='failed', updated_at=?, last_error=?, safe_to_retry=1, revision=revision+1 WHERE id=? AND state='queued'`,
				nowMs, string(errPayload), taskID,
			)
			_ = AppendEventTx(ctx, tx, taskID, "failed", nowMs, "", "source_image_missing", srcErr.Error())
			_ = tx.Commit()
		}
		return false, nil
	}

	attemptID := uuid.NewString()
	deadline := nowMs + TaskExecutionTimeoutMs
	tx, err := e.q.DB().BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE queue_tasks
		 SET state='dispatching', attempt_count=?, updated_at=?, active_attempt_id=?, connection_id=?, deadline_at=?, revision=revision+1
		 WHERE id=? AND state='queued' AND revision=?`,
		nextAttempt, nowMs, attemptID, connID, deadline, task.ID, task.Revision,
	)
	if err != nil {
		return false, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return false, nil
	}
	inputJSON, err := batches.MarshalCompact(task.Input)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO queue_attempts (id, task_id, number, connection_id, started_at, state,input,input_hash) VALUES (?, ?, ?, ?, ?, 'dispatching',?,?)`,
		attemptID, task.ID, nextAttempt, connID, nowMs, string(inputJSON), task.InputHash,
	); err != nil {
		return false, err
	}
	if err := AppendEventTx(ctx, tx, task.ID, "dispatching", nowMs, attemptID, "dispatched", ""); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}

	msg := FlowExecuteMessage{
		Type:          "flow-execute",
		TaskID:        task.ID,
		AttemptID:     attemptID,
		AttemptNumber: nextAttempt,
		Flow:          *task.Input.Flow,
		Original:      task.Input.Original,
		SourceImage:   srcImg,
	}
	if sendErr := e.transport.SendExecute(clientID, connID, msg); sendErr != nil {
		_ = NewQueueMutations(e.q).ApplyProgress(ctx, clientID, connID, QueueProgressMessage{
			Type:      "queue-progress",
			TaskID:    task.ID,
			AttemptID: attemptID,
			State:     "uncertain",
			Error: &QueueError{
				Code:    "ws_send_failed",
				Message: sendErr.Error(),
			},
		}, time.Now().UnixMilli())
		return false, nil
	}
	return true, nil
}

func decodeJSON(raw string, out any) error {
	if raw == "" {
		return errors.New("empty json")
	}
	return json.Unmarshal([]byte(raw), out)
}
