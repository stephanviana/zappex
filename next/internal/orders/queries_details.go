package orders

import (
	"context"
	"database/sql"
	"fmt"

	"flow-batch-automator/desktop/internal/materials"
)

func readDispatches(ctx context.Context, database *sql.DB, caps schemaCapabilities, orderID string) ([]DispatchSummary, error) {
	query := `SELECT c.id, c.state, c.message, NULL, NULL FROM order_dispatches d JOIN dispatch_commands c ON c.id=d.dispatch_id WHERE d.order_id=? ORDER BY c.rowid`
	if caps.hasDispatchClosures {
		query = `SELECT c.id, c.state, c.message, x.note, x.closed_at FROM order_dispatches d JOIN dispatch_commands c ON c.id=d.dispatch_id LEFT JOIN dispatch_closures x ON x.dispatch_id=c.id WHERE d.order_id=? ORDER BY c.rowid`
	}
	rows, err := database.QueryContext(ctx, query, orderID)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar envios do pedido")
	}
	defer rows.Close()
	out := []DispatchSummary{}
	for rows.Next() {
		var d DispatchSummary
		var closureNote sql.NullString
		var closedAt sql.NullInt64
		if err := rows.Scan(&d.ID, &d.State, &d.Message, &closureNote, &closedAt); err != nil {
			return nil, fmt.Errorf("falha ao ler envio do pedido")
		}
		if closedAt.Valid {
			orig := d.Message
			d.State = "cancelled"
			d.Message = "Grupo encerrado após revisão: " + closureNote.String
			d.Closure = &DispatchClosure{
				Note:            closureNote.String,
				At:              closedAt.Int64,
				OriginalMessage: orig,
			}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func readQueueCounts(ctx context.Context, database *sql.DB, caps schemaCapabilities, orderID string) (map[string]int, error) {
	filter := ""
	if caps.hasTaskSubstitutions {
		filter = " AND " + currentQueueTaskClause
	}
	rows, err := database.QueryContext(ctx, fmt.Sprintf(`SELECT q.state, COUNT(*) FROM queue_tasks q JOIN order_dispatches d ON d.batch_id=q.batch_id WHERE d.order_id=?%s GROUP BY q.state`, filter), orderID)
	if err != nil {
		return nil, fmt.Errorf("falha ao consultar fila do pedido")
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var state string
		var count int
		if err := rows.Scan(&state, &count); err != nil {
			return nil, fmt.Errorf("falha ao ler fila do pedido")
		}
		counts[state] = count
	}
	return counts, rows.Err()
}

func resolveDispatchedState(
	ctx context.Context,
	database *sql.DB,
	caps schemaCapabilities,
	orderID string,
	prep *rawPreparedOrder,
	dispatches []DispatchSummary,
	counts map[string]int,
) (string, bool) {
	planned := 0
	if prep != nil {
		for _, m := range prep.Manifests {
			planned += len(m.Tasks)
		}
	}
	closedTakes := 0
	if caps.hasDispatchClosures && caps.hasQueueTasks {
		closedTakes = closedTakeCount(ctx, database, caps, orderID)
	}
	total := planned - closedTakes
	hasClosure := false
	hasBlocked := false
	hasPending := false
	for _, d := range dispatches {
		if d.Closure != nil {
			hasClosure = true
		}
		if d.State == "blocked" {
			hasBlocked = true
		}
		if d.State == "pending" {
			hasPending = true
		}
	}
	terminal := counts["completed"] + counts["failed"] + counts["cancelled"]
	switch {
	case counts["uncertain"] > 0:
		return "uncertain", false
	case hasBlocked:
		return "blocked", false
	case planned > 0 && counts["completed"] == planned:
		return "completed", false
	case hasClosure && counts["completed"] == total && counts["queued"] == 0 && counts["dispatching"] == 0 && counts["submitted"] == 0 && counts["generating"] == 0 && counts["download_pending"] == 0 && !hasPending:
		if total > 0 {
			return "failed", true
		}
		return "cancelled", false
	case hasClosure && terminal == total && !hasPending:
		if terminal > 0 {
			return "failed", false
		}
		return "cancelled", false
	case total > 0 && counts["completed"] == total:
		return "completed", false
	case total > 0 && terminal == total:
		return "failed", false
	default:
		return "dispatched", false
	}
}

func closedTakeCount(ctx context.Context, database *sql.DB, caps schemaCapabilities, orderID string) int {
	sub := ""
	if caps.hasTaskSubstitutions {
		sub = " AND " + currentQueueTaskClause
	}
	query := fmt.Sprintf(
		`SELECT json_array_length(c.body,'$.manifest.tasks'),
		(SELECT COUNT(*) FROM queue_tasks q WHERE q.batch_id=d.batch_id AND q.state='completed'%s)
		FROM order_dispatches d
		JOIN dispatch_commands c ON c.id=d.dispatch_id
		JOIN dispatch_closures x ON x.dispatch_id=c.id
		WHERE d.order_id=?`, sub,
	)
	rows, err := database.QueryContext(ctx, query, orderID)
	if err != nil {
		return 0
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var planned, registered int
		if rows.Scan(&planned, &registered) == nil {
			total += planned - registered
		}
	}
	return total
}

func readOrderMaterials(ctx context.Context, database *sql.DB, products []OrderProduct) []materials.Material {
	seen := map[string]bool{}
	out := []materials.Material{}
	for _, p := range products {
		for _, id := range p.Materials {
			if seen[id] {
				continue
			}
			seen[id] = true
			if mat, err := materials.Get(ctx, database, id); err == nil {
				out = append(out, mat)
			}
		}
	}
	return out
}

func computeGenerationCounts(prep *rawPreparedOrder) GenerationCounts {
	var counts GenerationCounts
	if prep == nil {
		return counts
	}
	for _, m := range prep.Manifests {
		counts.Videos += len(m.Tasks)
		for _, task := range m.Tasks {
			if task.ReuseImageFrom == "" {
				counts.Images++
			}
		}
	}
	return counts
}

func canClearOrder(order Summary) bool {
	if order.ArchivedAt != nil || order.Lease != nil {
		return false
	}
	switch order.State {
	case "awaiting-preparation", "prepared", "completed", "failed", "cancelled":
	default:
		return false
	}
	for _, d := range order.Dispatches {
		if d.State == "pending" || d.State == "blocked" {
			return false
		}
	}
	for state, count := range order.Counts {
		if count > 0 && state != "completed" && state != "failed" && state != "cancelled" {
			return false
		}
	}
	return true
}
