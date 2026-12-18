package queue

import (
	"context"
	"database/sql"
)

func saveAttemptInput(ctx context.Context, tx *sql.Tx, taskID string, attempt int, raw, hash string, now int64) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO queue_input_versions(task_id,attempt_number,input,input_hash,created_at) VALUES(?,?,?,?,?)", taskID, attempt, raw, hash, now)
	return err
}
