package orders

import (
	"flow-batch-automator/desktop/internal/queue"
	"testing"
)

func TestMonitoringDistinguishesPartialClosureAndOpenFailure(t *testing.T) {
	report := OrderDiagnosticReport{Order: Summary{State: "failed"}}
	counts := map[string]int{"completed": 1, "failed": 2}
	files := []ConfirmedFile{{FilePath: "confirmed.mp4"}}
	status, _, _ := monitorState(report, counts, files, 1, 0, 0, true, true, false)
	if status != "partially_completed" {
		t.Fatal(status)
	}
	status, _, _ = monitorState(report, counts, files, 1, 0, 0, true, true, true)
	if status != "needs_review" {
		t.Fatal("open failure hidden", status)
	}
	status, _, _ = monitorState(report, map[string]int{}, nil, 0, 0, 0, true, true, false)
	if status != "cancelled" {
		t.Fatal("empty closure is not partial success", status)
	}
	report.Dispatches = []DispatchReview{{State: "queued"}}
	report.Tasks = []OrderTaskDiagnostic{{Task: queue.TaskSummary{ID: "active", State: "generating"}}}
	status, _, active := monitorState(report, map[string]int{"generating": 1}, nil, 3, 0, 0, true, false, false)
	if status != "in_progress" || active == nil || active.ID != "active" {
		t.Fatal(status, active)
	}
}
