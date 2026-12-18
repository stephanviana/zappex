package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/queue"
	"github.com/google/uuid"
)

func TestCatalogAndRegisteredFolder(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	database, err := db.OpenReadWrite(ctx, filepath.Join(root, "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	clientID, id := uuid.NewString(), uuid.NewString()
	_, err = database.Exec("INSERT INTO clients(id,extension_id,public_key,fingerprint,authorized_at) VALUES(?,'flow-browser','{}','test',1)", clientID)
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(root, "record.mp4")
	if err := os.WriteFile(filename, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	input, _ := batches.MarshalCompact(queue.TaskInput{Product: "Produto", Video: "Teste", Take: "Cena", Original: batches.OriginalPrompts{VideoPrompt: "Prompt exato"}})
	result, _ := batches.MarshalCompact(queue.QueueResult{FilePath: filename, FileSize: 7})
	_, err = database.Exec(`INSERT INTO queue_tasks(id,client_id,task_key,input,input_hash,state,attempt_count,max_attempts,revision,created_at,updated_at,next_attempt_at,result,safe_to_retry)
 VALUES(?,?,?,?,'hash','completed',1,1,1,1,2,1,?,0)`, id, clientID, uuid.NewString(), string(input), string(result))
	if err != nil {
		t.Fatal(err)
	}
	videos, err := List(ctx, database)
	if err != nil || len(videos) != 1 || videos[0].FileStatus != "available" || videos[0].Prompt != "Prompt exato" {
		t.Fatal(videos, err)
	}
	folder, err := Folder(ctx, database, id)
	if err != nil || folder != root {
		t.Fatal(folder, err)
	}
	if _, err := Folder(ctx, database, "../other.mp4"); err == nil {
		t.Fatal("unregistered path accepted")
	}
	if err := os.Rename(filename, filename+".moved"); err != nil {
		t.Fatal(err)
	}
	videos, err = List(ctx, database)
	if err != nil || videos[0].FileStatus != "missing" {
		t.Fatal(videos, err)
	}
	if _, err := Folder(ctx, database, id); err == nil {
		t.Fatal("missing file accepted")
	}
}
