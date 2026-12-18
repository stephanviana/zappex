package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

func TestPartialClosureKeepsConfirmedResult(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, clientID := setupAuthorizedExecutor(t, path)
	clients := security.NewClientStore(database)
	reference, err := materials.Import(ctx, database, t.TempDir(), bytes.NewReader(minimalPNGBytes()), "ref.png")
	if err != nil {
		t.Fatal(err)
	}
	production, err := CreateProduction(ctx, database, Production{ID: uuid.NewString(), Name: "Parcial", ReferenceID: reference.ID, Scenes: []Scene{
		{ID: "first", Name: "1", ImagePrompt: "foto", VideoPrompt: "vídeo"},
		{ID: "second", Name: "2", ReuseImageFrom: "first", VideoPrompt: "vídeo"},
		{ID: "third", Name: "3", ReuseImageFrom: "first", VideoPrompt: "vídeo"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Approve(ctx, path, nil, clients, production.ID, clientID, 1000); err != nil {
		t.Fatal(err)
	}
	store := batches.NewDispatchStore(database)
	records, err := store.ListOpenForClient(ctx, clientID)
	if err != nil {
		t.Fatal(err)
	}
	command := records[0].Command
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", clientID, command.Manifest.ID})
	project := uuid.NewString()
	if _, err := database.Exec("INSERT INTO flow_batches(id,client_id,name,mode,status,project_id,revision,created_at,updated_at) VALUES(?,?,'fixture','new-project','ready',?,1,1,1)", batchID, clientID, project); err != nil {
		t.Fatal(err)
	}
	refs := map[string]queue.FlowReference{}
	for _, take := range command.Manifest.Tasks {
		refs[take.ID] = queue.FlowReference{AssetID: uuid.NewString(), Name: take.Reference, MIME: reference.MIME, Bytes: reference.Size, SHA256: reference.SHA256}
	}
	tasks, err := queue.NewQueueMutations(queue.NewQueueDatabase(database)).EnqueueApproved(ctx, clientID, uuid.NewString(), queue.ApprovedTasks(command, batches.Batch{ID: batchID, ProjectID: &project}, refs), 1100)
	if err != nil {
		t.Fatal(err)
	}
	// Persist terminal fixture evidence. This test checks closure contracts, not Chrome.
	if _, err := database.Exec("UPDATE queue_tasks SET state='failed' WHERE batch_id=?", batchID); err != nil {
		t.Fatal(err)
	}
	result, _ := batches.MarshalCompact(queue.QueueResult{FilePath: "C:/Flow/confirmed.mp4", FileSize: 24})
	if _, err := database.Exec("UPDATE queue_tasks SET state='completed',result=? WHERE id=?", string(result), tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(ctx, clientID, batches.DispatchUpdate{ID: command.ID, State: "queued", Message: "fixture"}); err != nil {
		t.Fatal(err)
	}
	review, err := ReviewDispatch(ctx, path, clients, production.ID, command.ID)
	if err != nil || !review.Closable {
		t.Fatal(review, err)
	}
	if _, err := CloseDispatch(ctx, path, clients, production.ID, command.ID, review.ReviewHash, review.PreparationHash, "fixture closure", 2000); err != nil {
		t.Fatal(err)
	}
	summary, err := Get(ctx, path, production.ID)
	if err != nil || !summary.PartiallyCompleted {
		t.Fatal(summary, err)
	}
	monitoring, err := Monitor(ctx, path, clients, func(string) bool { return false }, production.ID, 2100)
	if err != nil || monitoring.Status != "partially_completed" || monitoring.ExpectedDownloads != 1 || len(monitoring.ConfirmedDownloads) != 1 {
		t.Fatal(monitoring, err)
	}
}
