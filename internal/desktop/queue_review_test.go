package desktop

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"zappex/internal/db"
	"zappex/internal/paths"
	"zappex/internal/queue"
)

func TestReviewUsesCurrentReceiptAndInvalidatesOldAuthorization(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "review.sqlite")
	svc := &Service{paths: paths.DesktopPaths{DatabasePath: path}}
	conn, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	client, task, old, current := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec("INSERT INTO clients(id,extension_id,public_key,fingerprint,authorized_at) VALUES(?,'flow-browser','{}','fixture',1)", client)
	exec("INSERT INTO queue_controls(client_id,running,operator_paused) VALUES(?,0,1)", client)
	input, _ := json.Marshal(queue.TaskInput{Flow: &queue.FlowSettings{ProjectID: uuid.NewString()}})
	exec(`INSERT INTO queue_tasks(id,client_id,task_key,input,input_hash,state,attempt_count,max_attempts,revision,created_at,updated_at,next_attempt_at)
 VALUES(?,?,'test',?,'hash','uncertain',2,2,4,1,2,1)`, task, client, string(input))
	for i, id := range []string{old, current} {
		exec("INSERT INTO queue_attempts(id,task_id,number,connection_id,started_at,finished_at,state) VALUES(?,?,?,'synthetic',1,2,'uncertain')", id, task, i+1)
	}
	checkpoint := func(id, stage string) {
		cp := queue.QueueCheckpointMessage{TaskID: task, AttemptID: id, Stage: stage, MediaID: "img-" + id, OperationID: "op-" + id}
		payload, _ := json.Marshal(cp)
		exec("INSERT INTO queue_checkpoints(task_id,attempt_id,stage,at,payload) VALUES(?,?,?,1,?)", task, id, stage, string(payload))
	}
	checkpoint(old, "image_generated")
	checkpoint(old, "video_submitted")
	checkpoint(current, "image_reused")
	if _, err := svc.authorizeRecovery(ctx, client, task, 4); err == nil {
		t.Fatal("reused an operation from an earlier attempt")
	}
	checkpoint(current, "video_submitted")
	history, err := svc.TakeReceipts(client, task)
	if err != nil || len(history.Attempts) != 2 || len(history.Checkpoints) != 4 {
		t.Fatal("receipt history was not preserved", history, err)
	}
	if _, err := svc.TakeReceipts(uuid.NewString(), task); err == nil {
		t.Fatal("read receipts belonging to another executor")
	}
	if _, err := svc.authorizeRecovery(ctx, client, task, 3); err == nil {
		t.Fatal("outdated review")
	}
	id, err := svc.authorizeRecovery(ctx, client, task, 4)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := svc.authorizeRecovery(ctx, client, task, 4); err != nil || same != id {
		t.Fatal("lost existing authorization", same, err)
	}
	dl := queue.NewDownloadRecoveries(queue.NewQueueDatabase(conn))
	record, err := dl.Status(ctx, id)
	if err != nil || record.Command.OperationID != "op-"+current || record.Command.ImageMediaID != "img-"+current {
		t.Fatal(record, err)
	}
	if err := svc.ResolveTake(client, task, 3, "failed"); err == nil {
		t.Fatal("accepted stale revision")
	}
	if err := svc.ResolveTake(client, task, 4, "failed"); err != nil {
		t.Fatal(err)
	}
	if _, err := dl.Action(ctx, client, queue.DownloadRecoveryAction{RecoveryID: id, Action: "claim"}, 5000); err == nil {
		t.Fatal("stale download authorized")
	}
	snap, err := svc.ExecutorQueue(client)
	if err != nil || snap.BlockedByReview || snap.Running || !snap.OperatorPaused || snap.Counts["failed"] != 1 {
		t.Fatal(snap, err)
	}
}
