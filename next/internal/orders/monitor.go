package orders

import (
	"context"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/queue"
)

func monitorExpected(ctx context.Context, path, orderID string, planned int) (int, bool, bool, error) {
	database, err := db.OpenReadOnly(path)
	if err != nil {
		return 0, false, false, err
	}
	defer database.Close()
	caps := detectCapabilities(ctx, database)
	omitted := closedTakeCount(ctx, database, caps, orderID)
	var closures int
	err = database.QueryRowContext(ctx, "SELECT COUNT(*) FROM dispatch_closures x JOIN order_dispatches d ON d.dispatch_id=x.dispatch_id WHERE d.order_id=?", orderID).Scan(&closures)
	if err != nil {
		return 0, false, false, err
	}
	var failures int
	err = database.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_tasks q JOIN order_dispatches d ON d.batch_id=q.batch_id
 WHERE d.order_id=? AND q.state='failed' AND NOT EXISTS(SELECT 1 FROM queue_task_substitutions s WHERE s.original_task_id=q.id)
 AND NOT EXISTS(SELECT 1 FROM dispatch_closures x WHERE x.dispatch_id=d.dispatch_id)`, orderID).Scan(&failures)
	return max(0, planned-omitted), closures > 0, failures > 0, err
}
func monitorState(diag OrderDiagnosticReport, counts map[string]int, files []ConfirmedFile, expected, pending, blocked int, connected, closed, openFailure bool) (string, string, *queue.TaskSummary) {
	var active *queue.TaskSummary
	for _, task := range diag.Tasks {
		if task.ReplacementID != "" {
			continue
		}
		switch task.Task.State {
		case "dispatching", "submitted", "generating", "download_pending":
			copy := task.Task
			active = &copy
		}

	}
	if closed && !openFailure && len(files) > 0 && active == nil && pending == 0 && blocked == 0 && counts["queued"] == 0 && counts["uncertain"] == 0 && len(files) == expected {
		return "partially_completed", "dispatches_closed", nil
	}
	if closed && expected == 0 && !openFailure && active == nil && counts["queued"] == 0 && pending == 0 && blocked == 0 {
		return "cancelled", "dispatches_closed", nil
	}
	if diag.Order.State == "cancelled" {
		return "cancelled", "order_cancelled", active
	}
	if counts["uncertain"] > 0 || blocked > 0 || openFailure {
		return "needs_review", "take_or_dispatch_requires_review", active
	}
	if expected > 0 && len(files) == expected && counts["completed"] == expected {
		return "completed", "", active
	}
	if len(diag.Dispatches) == 0 {
		return "not_dispatched", "order_not_dispatched", active
	}
	if active != nil {
		return "in_progress", "", active
	}
	if pending > 0 || counts["queued"] > 0 {
		if !connected {
			return "executor_disconnected", "executor_disconnected", nil
		}
		if diag.OperatorPaused || !diag.QueueRunning {
			return "paused", "queue_paused", nil
		}
		return "in_progress", "", nil
	}
	return "needs_review", "incomplete_downloads", nil
}
