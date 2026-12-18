package queue

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/security"
)

// AllTaskStates enumerates all valid task states matching queueSnapshotSchema.
var AllTaskStates = []string{
	"queued",
	"dispatching",
	"submitted",
	"generating",
	"download_pending",
	"completed",
	"failed",
	"uncertain",
	"cancelled",
}

// QueueDatabase wraps SQLite persistence queries and low-level mutations for queue tables.
type QueueDatabase struct {
	db *sql.DB
}

// NewQueueDatabase creates a QueueDatabase wrapper around an open SQLite handle.
func NewQueueDatabase(database *sql.DB) *QueueDatabase {
	return &QueueDatabase{db: database}
}

// DB exposes the underlying *sql.DB for cross-service queries.
func (q *QueueDatabase) DB() *sql.DB {
	return q.db
}

// HashJSON returns the lowercase hex SHA-256 of compact JSON with HTML escaping disabled.
func HashJSON(value any) (string, error) {
	raw, err := batches.MarshalCompact(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// ControlState returns (running, operatorPaused) for clientID, defaulting to false, false.
func (q *QueueDatabase) ControlState(ctx context.Context, clientID string) (running bool, paused bool, err error) {
	var r, p int
	scanErr := q.db.QueryRowContext(ctx,
		`SELECT running, operator_paused FROM queue_controls WHERE client_id=?`,
		clientID,
	).Scan(&r, &p)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return false, false, nil
	}
	if scanErr != nil {
		return false, false, scanErr
	}
	return r == 1, p == 1, nil
}

// GetTask fetches one TaskRecord by UUID.
func (q *QueueDatabase) GetTask(ctx context.Context, taskID string) (TaskRecord, error) {
	return scanTask(q.db.QueryRowContext(ctx,
		`SELECT sequence, id, client_id, task_key, COALESCE(batch_id, ''), input, input_hash, state,
		        attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at,
		        COALESCE(active_attempt_id, ''), COALESCE(connection_id, ''), COALESCE(deadline_at, 0),
		        COALESCE(generation_id, ''), COALESCE(result, ''), COALESCE(last_error, ''), safe_to_retry
		 FROM queue_current_tasks WHERE id=?`,
		taskID,
	))
}

// GetTaskByKey fetches one TaskRecord by (client_id, task_key).
func (q *QueueDatabase) GetTaskByKey(ctx context.Context, clientID, taskKey string) (TaskRecord, error) {
	return scanTask(q.db.QueryRowContext(ctx,
		`SELECT sequence, id, client_id, task_key, COALESCE(batch_id, ''), input, input_hash, state,
		        attempt_count, max_attempts, revision, created_at, updated_at, next_attempt_at,
		        COALESCE(active_attempt_id, ''), COALESCE(connection_id, ''), COALESCE(deadline_at, 0),
		        COALESCE(generation_id, ''), COALESCE(result, ''), COALESCE(last_error, ''), safe_to_retry
		 FROM queue_current_tasks WHERE client_id=? AND task_key=?`,
		clientID, taskKey,
	))
}

// AppendEventTx appends an immutable state transition record to queue_events.
func AppendEventTx(ctx context.Context, tx *sql.Tx, taskID, state string, at int64, attemptID, reason, errText string) error {
	var attArg, errArg any
	if attemptID != "" {
		attArg = attemptID
	}
	if errText != "" {
		errArg = errText
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO queue_events (task_id, state, at, attempt_id, reason, error) VALUES (?, ?, ?, ?, ?, ?)`,
		taskID, state, at, attArg, reason, errArg,
	)
	return err
}

// ListCheckpoints returns chronological checkpoints for a task or attempt.
func (q *QueueDatabase) ListCheckpoints(ctx context.Context, taskID string) ([]TaskCheckpoint, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT sequence, task_id, attempt_id, stage, at, payload FROM queue_checkpoints WHERE task_id=? ORDER BY sequence ASC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TaskCheckpoint{}
	for rows.Next() {
		var cp TaskCheckpoint
		if err := rows.Scan(&cp.Sequence, &cp.TaskID, &cp.AttemptID, &cp.Stage, &cp.At, &cp.Payload); err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, rows.Err()
}

// ListEvents returns chronological queue events for a task.
func (q *QueueDatabase) ListEvents(ctx context.Context, taskID string) ([]TaskEvent, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT sequence, task_id, state, at, COALESCE(attempt_id, ''), reason, COALESCE(error, '')
		 FROM queue_events WHERE task_id=? ORDER BY sequence ASC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TaskEvent{}
	for rows.Next() {
		var ev TaskEvent
		if err := rows.Scan(&ev.Sequence, &ev.TaskID, &ev.State, &ev.At, &ev.AttemptID, &ev.Reason, &ev.Error); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ListAttempts returns attempt rows for a task ordered by number ASC.
func (q *QueueDatabase) ListAttempts(ctx context.Context, taskID string) ([]TaskAttempt, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, task_id, number, connection_id, started_at, finished_at, state, COALESCE(generation_id, ''), COALESCE(error, ''), COALESCE(input,''),COALESCE(input_hash,'')
		 FROM queue_attempts WHERE task_id=? ORDER BY number ASC`,
		taskID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TaskAttempt{}
	for rows.Next() {
		var att TaskAttempt
		var fin sql.NullInt64
		var inputRaw string
		if err := rows.Scan(&att.ID, &att.TaskID, &att.Number, &att.ConnectionID, &att.StartedAt, &fin, &att.State, &att.GenerationID, &att.Error, &inputRaw, &att.InputHash); err != nil {
			return nil, err
		}
		if inputRaw != "" {
			var input TaskInput
			if err := json.Unmarshal([]byte(inputRaw), &input); err != nil {
				return nil, err
			}
			att.Input = &input
		}
		if fin.Valid {
			v := fin.Int64
			att.FinishedAt = &v
		}
		out = append(out, att)
	}
	return out, rows.Err()
}

func scanTask(row interface{ Scan(...any) error }) (TaskRecord, error) {
	var t TaskRecord
	var safeInt int
	err := row.Scan(
		&t.Sequence, &t.ID, &t.ClientID, &t.TaskKey, &t.BatchID, &t.InputRaw, &t.InputHash, &t.State,
		&t.AttemptCount, &t.MaxAttempts, &t.Revision, &t.CreatedAt, &t.UpdatedAt, &t.NextAttemptAt,
		&t.ActiveAttemptID, &t.ConnectionID, &t.DeadlineAt, &t.GenerationID, &t.ResultRaw, &t.LastErrorRaw, &safeInt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return TaskRecord{}, security.NotFound("Take não encontrado.")
	}
	if err != nil {
		return TaskRecord{}, err
	}
	t.SafeToRetry = safeInt == 1
	if err := json.Unmarshal([]byte(t.InputRaw), &t.Input); err != nil {
		return TaskRecord{}, err
	}
	if t.ResultRaw != "" {
		var res QueueResult
		if err := json.Unmarshal([]byte(t.ResultRaw), &res); err == nil {
			t.Result = &res
		}
	}
	if t.LastErrorRaw != "" {
		var qe QueueError
		if err := json.Unmarshal([]byte(t.LastErrorRaw), &qe); err == nil {
			t.LastError = &qe
		}
	}
	return t, nil
}
