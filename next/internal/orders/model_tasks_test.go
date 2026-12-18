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

func TestModelReplacementRemapsImagesAndPreservesSources(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_, clientID := setupAuthorizedExecutor(t, path)
	mat, err := materials.Import(ctx, database, t.TempDir(), bytes.NewReader(minimalPNGBytes()), "ref.png")
	if err != nil {
		t.Fatal(err)
	}
	plan := Production{ID: uuid.NewString(), Name: "Modelo", ReferenceID: mat.ID, Scenes: []Scene{
		{ID: "generator", Name: "Cena 1", ImagePrompt: "foto", VideoPrompt: "vídeo"},
		{ID: "reuse", Name: "Cena 2", ReuseImageFrom: "generator", VideoPrompt: "vídeo 2"},
	}}
	prepared, err := CreateProduction(ctx, database, plan)
	if err != nil {
		t.Fatal(err)
	}
	order, err := Approve(ctx, path, nil, security.NewClientStore(database), prepared.ID, clientID, 2000)
	if err != nil {
		t.Fatal(err)
	}
	records, err := batches.NewDispatchStore(database).ListOpenForClient(ctx, clientID)
	if err != nil {
		t.Fatal(err)
	}
	cmd := records[0].Command
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", clientID, cmd.Manifest.ID})
	project := uuid.NewString()
	if _, err := database.Exec("INSERT INTO flow_batches(id,client_id,name,mode,status,project_id,revision,created_at,updated_at) VALUES(?,?,'fixture','new-project','ready',?,1,1,1)", batchID, clientID, project); err != nil {
		t.Fatal(err)
	}
	refs := map[string]queue.FlowReference{}
	for _, take := range cmd.Manifest.Tasks {
		refs[take.ID] = queue.FlowReference{AssetID: uuid.NewString(), Name: take.Reference, MIME: mat.MIME, Bytes: mat.Size, SHA256: mat.SHA256}
	}
	inputs := queue.ApprovedTasks(cmd, batches.Batch{ID: batchID, ProjectID: &project}, refs)
	mutations := queue.NewQueueMutations(queue.NewQueueDatabase(database))
	tasks, err := mutations.EnqueueApproved(ctx, clientID, uuid.NewString(), inputs, 2100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE queue_tasks SET state='failed',attempt_count=1,safe_to_retry=1,last_error='{"code":"flow_model_unavailable"}' WHERE id=?`, tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := batches.NewDispatchStore(database).Update(ctx, clientID, batches.DispatchUpdate{ID: cmd.ID, State: "queued", Message: "fixture"}); err != nil {
		t.Fatal(err)
	}
	result, err := ReplaceOrderImageModel(ctx, path, order.ID, ModelReplacementRequest{RequestID: uuid.NewString(), PreparationHash: *order.PreparationHash, ImageModel: "HARBOR_SEAL", UserAuthorized: true}, 2200)
	if err != nil || result.Updated != 2 {
		t.Fatal(result, err)
	}
	var generatorID, reuseID string
	_ = database.QueryRow("SELECT replacement_task_id FROM queue_task_substitutions WHERE original_task_id=?", tasks[0].ID).Scan(&generatorID)
	_ = database.QueryRow("SELECT replacement_task_id FROM queue_task_substitutions WHERE original_task_id=?", tasks[1].ID).Scan(&reuseID)
	q := queue.NewQueueDatabase(database)
	generator, err := q.GetTask(ctx, generatorID)
	if err != nil {
		t.Fatal(err)
	}
	reused, err := q.GetTask(ctx, reuseID)
	if err != nil {
		t.Fatal(err)
	}
	if generator.Input.Flow.ImageModel != "HARBOR_SEAL" || reused.Input.Flow.ImageSourceTaskKey != generator.TaskKey {
		t.Fatal(generator, reused)
	}
	original, err := q.GetTask(ctx, tasks[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if original.Input.Flow.ImageModel != inputs[0].Flow.ImageModel || original.State != "cancelled" {
		t.Fatal("source overwritten")
	}
	var position int
	_ = database.QueryRow("SELECT position FROM queue_task_positions WHERE id=?", generator.ID).Scan(&position)
	if int64(position) != original.Sequence {
		t.Fatal("replacement lost original position")
	}
	if _, err := database.Exec("INSERT INTO queue_attempts(id,task_id,number,connection_id,started_at,state) VALUES(?,?,1,'fixture',1,'failed')", uuid.NewString(), generator.ID); err != nil {
		t.Fatal(err)
	}
	var attemptID string
	_ = database.QueryRow("SELECT id FROM queue_attempts WHERE task_id=?", generator.ID).Scan(&attemptID)
	if _, err := database.Exec("INSERT INTO queue_checkpoints(task_id,attempt_id,stage,at,payload) VALUES(?,?,'reference_uploaded',1,'{}')", generator.ID, attemptID); err != nil {
		t.Fatal(err)
	}
	_, err = ReplaceOrderImageModel(ctx, path, order.ID, ModelReplacementRequest{RequestID: uuid.NewString(), PreparationHash: *order.PreparationHash, ImageModel: "BELUGA", UserAuthorized: true}, 2300)
	if err == nil {
		t.Fatal("checkpoint allowed model replacement")
	}
	var versions int
	if err := database.QueryRow("SELECT COUNT(*) FROM order_model_replacements WHERE order_id=?", order.ID).Scan(&versions); err != nil || versions != 1 {
		t.Fatal("failed replacement was not rolled back", versions, err)
	}

}
