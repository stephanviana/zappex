package queue

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"flashflow/internal/db"
	"github.com/google/uuid"
)

func TestRevisionPreservesInputAndAttemptHistory(t *testing.T) {
	t.Run("speech", func(t *testing.T) { testRevisionHistory(t, false) })
	t.Run("silent", func(t *testing.T) { testRevisionHistory(t, true) })
}
func testRevisionHistory(t *testing.T, silent bool) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	clientID, batchID := seedClientBatchAndQueueControl(t, path)
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var projectID string
	if err := database.QueryRow("SELECT project_id FROM flow_batches WHERE id=?", batchID).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	q := NewQueueDatabase(database)
	mutations := NewQueueMutations(q)
	transport := &fakeTransport{connected: map[string]string{clientID: "conn-1"}}
	engine := NewEngine(q, transport)
	initial := sampleTask(batchID, projectID, uuid.NewString(), "")
	if silent {
		initial.Original.Copy = ""
		initial.Original.VideoPrompt = "Som ambiente sem narração"
	}
	tasks, err := mutations.EnqueueApproved(ctx, clientID, uuid.NewString(), []TaskInput{initial}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	id := tasks[0].ID
	if err := engine.Tick(ctx, 1100); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, time.Second)
	snapshot, err := NewQueueRepository(q).Snapshot(bounded, clientID)
	cancel()
	if err != nil || len(snapshot.Tasks) != 1 {
		t.Fatal("active snapshot blocked SQLite", snapshot, err)
	}
	attempt := transport.sent[0].AttemptID
	if err := mutations.RecordCheckpoint(ctx, clientID, "conn-1", QueueCheckpointMessage{Type: "queue-checkpoint", TaskID: id, AttemptID: attempt, Stage: "image_generated", MediaID: "IMG_1"}, 1200); err != nil {
		t.Fatal(err)
	}
	if err := mutations.ApplyProgress(ctx, clientID, "conn-1", QueueProgressMessage{TaskID: id, AttemptID: attempt, State: "failed", Error: &QueueError{Code: "confirmed_failure"}}, 1300); err != nil {
		t.Fatal(err)
	}
	failed, err := q.GetTask(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	store := NewFlowRevisionStore(q)
	content := RevisionContent{OriginalPrompts: initial.Original, Reason: "Corrigir direção"}
	content.Copy = "Nova fala"
	content.VideoPrompt = "Direção revisada. Nova fala"
	content.ImagePrompt = ""
	if silent {
		content.Copy = ""
		content.VideoPrompt = "Plano fixo sem diálogos"
	}
	expectedCopy := content.Copy
	revision, err := store.Prepare(ctx, id, TakeRevisionSubmission{RequestID: uuid.NewString(), ExpectedRevision: failed.Revision, Content: &content}, true, false, 1500)
	if err != nil {
		t.Fatal(err)
	}
	if revision.ApprovedAt == nil {
		t.Fatal("missing approval")
	}
	var originalRaw, originalHash string
	if err := database.QueryRow("SELECT input,input_hash FROM queue_tasks WHERE id=?", id).Scan(&originalRaw, &originalHash); err != nil {
		t.Fatal(err)
	}
	expectedHash, _ := HashJSON(initial)
	if originalHash != expectedHash {
		t.Fatal("original input changed")
	}
	revised, err := q.GetTask(ctx, id)
	if err != nil || revised.Input.Original.Copy != expectedCopy || revised.Input.Flow.Approval.ImageGenerations != 0 {
		t.Fatal(revised, err)
	}
	if err := engine.Tick(ctx, 1600); err != nil {
		t.Fatal(err)
	}
	if len(transport.sent) != 2 || transport.sent[1].Original.Copy != expectedCopy || transport.sent[1].SourceImage == nil {
		t.Fatal(transport.sent)
	}
	history, err := q.ListAttempts(ctx, id)
	if err != nil || len(history) != 2 {
		t.Fatal(history, err)
	}
	if history[0].Input == nil || history[0].Input.Original.Copy != initial.Original.Copy || history[1].Input.Original.Copy != expectedCopy {
		t.Fatal(history)
	}
	if _, err := database.Exec("UPDATE queue_input_versions SET input='{}' WHERE task_id=?", id); err == nil {
		t.Fatal("immutable version changed")
	}
	if _, err := database.Exec("UPDATE queue_tasks SET input='{}' WHERE id=?", id); err == nil {
		t.Fatal("original input changed")
	}
	if _, err := database.Exec("UPDATE queue_attempts SET input='{}' WHERE task_id=?", id); err == nil {
		t.Fatal("sent snapshot changed")
	}

}
