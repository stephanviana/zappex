package queue

import (
	"path/filepath"
	"testing"

	"flashflow/internal/db"
	"github.com/google/uuid"
)

func TestActivityWarningStopsFollowingTakesUntilOperatorStart(t *testing.T) {
	for _, state := range []string{"failed", "uncertain"} {
		t.Run(state, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "queue.sqlite")
			client, batch := seedClientBatchAndQueueControl(t, path)
			database, err := db.OpenReadWrite(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			q := NewQueueDatabase(database)
			mutation := NewQueueMutations(q)
			tr := &fakeTransport{connected: map[string]string{client: "conn"}}
			engine := NewEngine(q, tr)
			project := uuid.NewString()
			tasks, err := mutation.EnqueueApproved(ctx, client, uuid.NewString(), []TaskInput{
				sampleTask(batch, project, uuid.NewString(), ""),
				sampleTask(batch, project, uuid.NewString(), ""),
			}, 1000)
			if err != nil {
				t.Fatal(err)
			}
			if err := engine.Tick(ctx, 2000); err != nil || len(tr.sent) != 1 {
				t.Fatal(err, tr.sent)
			}
			err = mutation.ApplyProgress(ctx, client, "conn", QueueProgressMessage{
				TaskID: tasks[0].ID, AttemptID: tr.sent[0].AttemptID, State: state, Error: &QueueError{Code: "flow_unusual_activity"},
			}, 3000)
			if err != nil {
				t.Fatal(err)
			}
			if err := database.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := db.OpenReadWrite(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			q = NewQueueDatabase(reopened)
			mutation = NewQueueMutations(q)
			engine = NewEngine(q, tr)
			if running, err := mutation.Control(ctx, client, "start", false); err != nil || running {
				t.Fatal("automatic restart", running, err)
			}
			if err := engine.Tick(ctx, 5000000); err != nil || len(tr.sent) != 1 {
				t.Fatal("next take sent", err)
			}
			snap, err := NewQueueRepository(q).Snapshot(ctx, client)
			if err != nil || !snap.OperatorPaused || snap.Running || snap.Counts[state] != 1 || snap.Counts["queued"] != 1 {
				t.Fatal(err, snap)
			}
			running, err := mutation.Control(ctx, client, "start", true)
			if state == "uncertain" {
				if err == nil || running {
					t.Fatal("uncertain take must be reviewed")
				}
				req := QueueActionRequest{TaskID: tasks[0].ID, Action: "resolve", RequestID: uuid.NewString(), ExpectedRevision: snap.Tasks[0].Revision, Outcome: "not_submitted"}
				if _, err := mutation.Action(ctx, client, req, 5000001, "desktop", nil); err != nil {
					t.Fatal(err)
				}
				if err := engine.Tick(ctx, 5000002); err != nil || len(tr.sent) != 1 {
					t.Fatal("resume without permission", err)
				}
				running, err = mutation.Control(ctx, client, "start", true)
			}
			if err != nil || !running {
				t.Fatal(err)
			}
			if err := engine.Tick(ctx, 5001000); err != nil || len(tr.sent) != 2 || tr.sent[1].TaskID != tasks[1].ID {
				t.Fatal("expected only next take after explicit start", err)
			}
		})
	}
}
