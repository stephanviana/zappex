package queue

import (
	"context"
	"database/sql"

	"zappex/internal/flowtiming"
)

const nextDispatchKey = "flow_next_dispatch_at_ms"

// Draw once in the completion transaction. The global deadline also covers
// takes enqueued after the download, even if the scheduler has restarted.
func scheduleAfterDownload(ctx context.Context, tx *sql.Tx, nowMs int64) error {
	until := nowMs + flowtiming.AfterDownload().Milliseconds()
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO application_metadata(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=MAX(CAST(value AS INTEGER),?)
		RETURNING value`, nextDispatchKey, until, until).Scan(&until); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE queue_tasks SET next_attempt_at=? WHERE state='queued' AND next_attempt_at<?`,
		until, until)
	return err
}
