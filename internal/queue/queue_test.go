package queue

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"zappex/internal/batches"
	"zappex/internal/db"
)

type fakeTransport struct {
	mu        sync.Mutex
	connected map[string]string
	sent      []FlowExecuteMessage
}

func (f *fakeTransport) IsConnected(clientID string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	conn, ok := f.connected[clientID]
	return conn, ok
}

func (f *fakeTransport) SendExecute(_ string, _ string, msg FlowExecuteMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, msg)
	return nil
}

func seedClientBatchAndQueueControl(t *testing.T, dbPath string) (string, string) {
	t.Helper()
	ctx := context.Background()
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	clientID := uuid.NewString()
	batchID := uuid.NewString()
	projID := uuid.NewString()
	if _, err := database.ExecContext(ctx,
		`INSERT INTO clients (id, extension_id, public_key, fingerprint, authorized_at) VALUES (?, 'flow-browser', '{}', ?, 1000)`,
		clientID, "fp-"+clientID[:8],
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}
	if _, err := database.ExecContext(ctx,
		`INSERT INTO flow_batches (id, client_id, name, mode, status, project_id, revision, created_at, updated_at)
		 VALUES (?, ?, 'Batch Q', 'new-project', 'ready', ?, 1, 1000, 1000)`,
		batchID, clientID, projID,
	); err != nil {
		t.Fatalf("insert batch: %v", err)
	}
	if _, err := database.ExecContext(ctx,
		`INSERT INTO queue_controls (client_id, running, operator_paused) VALUES (?, 1, 0)`,
		clientID,
	); err != nil {
		t.Fatalf("insert queue control: %v", err)
	}
	return clientID, batchID
}

func sampleTask(batchID, projectID, key, reuseSourceKey string) TaskInput {
	imgs := 1
	if reuseSourceKey != "" {
		imgs = 0
	}
	return TaskInput{
		TaskKey:     key,
		Product:     "Produto Q",
		Video:       "factory · #1",
		Format:      "9:16",
		Take:        "gancho",
		References:  []any{},
		Original:    batches.OriginalPrompts{ImagePrompt: "Foto", VideoPrompt: "Video", Copy: "Fala"},
		Executor:    "google-flow",
		MaxAttempts: 1,
		Flow: &FlowSettings{
			BatchID:            batchID,
			ProjectID:          projectID,
			ImageModel:         "BELUGA_THINKING_MED",
			VideoModel:         "veo_3_1_i2v_lite",
			Aspect:             "9:16",
			Driver:             "browser-ui",
			MaxVideoCredits:    25,
			ImageSourceTaskKey: reuseSourceKey,
			Reference: FlowReference{
				AssetID: uuid.NewString(),
				Name:    "ref.png",
				MIME:    "image/png",
				Bytes:   123,
				SHA256:  strings.Repeat("a", 64),
			},
			Approval: FlowApproval{ApprovedAt: 1000, ImageGenerations: imgs, VideoGenerations: 1},
		},
	}
}

func TestQueueEngineDispatchReuseAndSpacing(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "queue.sqlite")
	clientID, batchID := seedClientBatchAndQueueControl(t, dbPath)
	otherClient, otherBatch := seedClientBatchAndQueueControl(t, dbPath)

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	var projectID string
	_ = database.QueryRowContext(ctx, `SELECT project_id FROM flow_batches WHERE id=?`, batchID).Scan(&projectID)

	qDB := NewQueueDatabase(database)
	mut := NewQueueMutations(qDB)
	tr := &fakeTransport{connected: map[string]string{clientID: "conn-1"}}
	eng := NewEngine(qDB, tr)

	genKey := uuid.NewString()
	reuseKey := uuid.NewString()
	chainedKey := uuid.NewString()

	// Chained reuse must be rejected.
	if _, err := mut.EnqueueApproved(ctx, clientID, uuid.NewString(), []TaskInput{
		sampleTask(batchID, projectID, genKey, ""),
		sampleTask(batchID, projectID, reuseKey, genKey),
		sampleTask(batchID, projectID, chainedKey, reuseKey),
	}, 2000); err == nil {
		t.Fatal("expected chained image reuse to be rejected")
	}

	summaries, err := mut.EnqueueApproved(ctx, clientID, uuid.NewString(), []TaskInput{
		sampleTask(batchID, projectID, genKey, ""),
		sampleTask(batchID, projectID, reuseKey, genKey),
	}, 2000)
	if err != nil || len(summaries) != 2 {
		t.Fatalf("enqueue failed: %v", err)
	}

	// Tick dispatches generator task #1.
	if err := eng.Tick(ctx, 2100); err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if len(tr.sent) != 1 || tr.sent[0].TaskID != summaries[0].ID {
		t.Fatalf("expected generator dispatch, got %#v", tr.sent)
	}

	imgMedia := "CAUS123456"
	result := &QueueResult{FilePath: "C:/Flow/01.mp4", FileSize: 999, CompletedAt: 5000, ImageMediaID: imgMedia, OperationID: "OP1", VideoMediaID: "VID1", DownloadID: uuid.NewString()}
	progress := QueueProgressMessage{Type: "queue-progress", TaskID: summaries[0].ID, AttemptID: tr.sent[0].AttemptID, State: "download_pending"}
	if err := mut.ApplyProgress(ctx, clientID, "wrong-connection", progress, 4000); err == nil {
		t.Fatal("foreign connection accepted")
	}
	if err := mut.ApplyProgress(ctx, clientID, "conn-1", progress, 4000); err != nil {
		t.Fatal(err)
	}
	progress.State = "completed"
	progress.Result = result
	if err := mut.ApplyProgress(ctx, clientID, "conn-1", progress, 5000); err == nil {
		t.Fatal("missing checkpoints accepted")
	}
	for _, cp := range []QueueCheckpointMessage{
		{Stage: "reference_uploaded", MediaID: "ref1"},
		{Stage: "image_generated", MediaID: imgMedia},
		{Stage: "video_submitted", OperationID: result.OperationID},
		{Stage: "video_ready", MediaID: result.VideoMediaID},
		{Stage: "download_started", DownloadID: result.DownloadID},
	} {
		cp.Type = "queue-checkpoint"
		cp.TaskID = progress.TaskID
		cp.AttemptID = progress.AttemptID
		if err := mut.RecordCheckpoint(ctx, clientID, "conn-1", cp, 4200); err != nil {
			t.Fatal(err)
		}
	}
	guid := result.DownloadID
	result.DownloadID = uuid.NewString()
	if err := mut.ApplyProgress(ctx, clientID, "conn-1", progress, 5000); err == nil {
		t.Fatal("mismatched download accepted")
	}
	result.DownloadID = guid
	if err := mut.ApplyProgress(ctx, clientID, "conn-1", progress, 5000); err != nil {
		t.Fatal(err)
	}

	pending, err := qDB.GetTask(ctx, summaries[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	until := pending.NextAttemptAt
	if until < 5000+90_000 || until > 5000+120_000 {
		t.Fatalf("unexpected download delay: %d ms", until-5000)
	}

	// A task added on another client after completion must observe the same deadline.
	var otherProject string
	if err := database.QueryRowContext(ctx, "SELECT project_id FROM flow_batches WHERE id=?", otherBatch).Scan(&otherProject); err != nil {
		t.Fatal(err)
	}
	if _, err := mut.EnqueueApproved(ctx, otherClient, uuid.NewString(), []TaskInput{
		sampleTask(otherBatch, otherProject, uuid.NewString(), ""),
	}, 6000); err != nil {
		t.Fatal(err)
	}
	tr.connected[otherClient] = "conn-2"
	eng = NewEngine(NewQueueDatabase(database), tr)
	if err := eng.Tick(ctx, until-1); err != nil || len(tr.sent) != 1 {
		t.Fatal("early dispatch after scheduler restart", err, tr.sent)
	}
	if err := eng.Tick(ctx, until); err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	if len(tr.sent) != 2 || tr.sent[1].SourceImage == nil || tr.sent[1].SourceImage.MediaID != imgMedia || tr.sent[1].SourceImage.TaskID != summaries[0].ID {
		t.Fatalf("expected resolved SourceImage %s on reuse task, got %#v", imgMedia, tr.sent)
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	frame := QueueCheckpointMessage{SourceTaskID: summaries[0].ID, MediaID: imgMedia}
	if err := verifyReusedFrame(ctx, tx, summaries[1].ID, genKey, frame); err != nil {
		t.Fatal(err)
	}
	frame.MediaID = "different"
	if err := verifyReusedFrame(ctx, tx, summaries[1].ID, genKey, frame); err == nil {
		t.Fatal("mismatched source image accepted")
	}
}

func TestDownloadRecoveryAndCompletedRevision(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "recovery.sqlite")
	clientID, batchID := seedClientBatchAndQueueControl(t, dbPath)

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	var projectID string
	_ = database.QueryRowContext(ctx, `SELECT project_id FROM flow_batches WHERE id=?`, batchID).Scan(&projectID)

	qDB := NewQueueDatabase(database)
	mut := NewQueueMutations(qDB)
	dl := NewDownloadRecoveries(qDB)
	revStore := NewFlowRevisionStore(qDB)
	tr := &fakeTransport{connected: map[string]string{clientID: "conn-1"}}
	eng := NewEngine(qDB, tr)

	sums, err := mut.EnqueueApproved(ctx, clientID, uuid.NewString(), []TaskInput{
		sampleTask(batchID, projectID, uuid.NewString(), ""),
	}, 1000)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	_ = eng.Tick(ctx, 1100)
	attID := tr.sent[0].AttemptID

	_ = mut.RecordCheckpoint(ctx, clientID, "conn-1", QueueCheckpointMessage{Type: "queue-checkpoint", TaskID: sums[0].ID, AttemptID: attID, Stage: "image_generated", MediaID: "IMG_OK_1"}, 1200)
	_ = mut.RecordCheckpoint(ctx, clientID, "conn-1", QueueCheckpointMessage{Type: "queue-checkpoint", TaskID: sums[0].ID, AttemptID: attID, Stage: "video_submitted", OperationID: "OP_OK_1"}, 1300)

	// Simulate uncertain failure during download.
	if err := mut.ApplyProgress(ctx, clientID, "conn-1", QueueProgressMessage{
		Type:      "queue-progress",
		TaskID:    sums[0].ID,
		AttemptID: attID,
		State:     "uncertain",
		Error:     &QueueError{Code: "download_lost", Message: "Lost"},
	}, 1400); err != nil {
		t.Fatalf("uncertain apply: %v", err)
	}

	taskUncert, _ := qDB.GetTask(ctx, sums[0].ID)
	info, err := NewQueueRepository(qDB).SummaryByID(ctx, taskUncert.ID)
	if err != nil || info.Review == nil || !info.Review.CanRecover || !info.Review.HasReceipt || info.Review.OperationID != "OP_OK_1" || info.Review.AttemptID != attID || info.Review.ProjectID != projectID {
		t.Fatal(info.Review, err)
	}
	if _, err := mut.Action(ctx, clientID, QueueActionRequest{RequestID: uuid.NewString(), ExpectedRevision: info.Revision, TaskID: info.ID, Action: "resolve", Outcome: "not_submitted"}, 1450, "desktop", nil); err == nil {
		t.Fatal("contradiction with recorded generation accepted")
	}
	recov, err := dl.Authorize(ctx, sums[0].ID, DownloadRecoveryApproval{
		RequestID:        uuid.NewString(),
		ExpectedRevision: taskUncert.Revision,
		UserAuthorized:   true,
	}, 1500)
	if err != nil {
		t.Fatalf("authorize download recovery: %v", err)
	}
	if _, err := dl.Action(ctx, clientID, DownloadRecoveryAction{RecoveryID: recov.ID, Action: "claim"}, 1600); err != nil {
		t.Fatalf("claim recovery: %v", err)
	}
	guid := uuid.NewString()
	complete := DownloadRecoveryAction{RecoveryID: recov.ID, Action: "complete", Result: &QueueResult{ImageMediaID: "IMG_OK_1", OperationID: "OP_OK_1", VideoMediaID: "VID_99", FilePath: "C:/Flow/recov.mp4", FileSize: 2048, CompletedAt: 1700, DownloadID: guid}}
	if _, err := dl.Action(ctx, clientID, complete, 1601); err == nil {
		t.Fatal("unconfirmed recovery accepted")
	}
	for _, action := range []DownloadRecoveryAction{
		{RecoveryID: recov.ID, Action: "video_ready", MediaID: "VID_99"},
		{RecoveryID: recov.ID, Action: "download_started", DownloadID: guid},
		complete,
	} {
		if _, err := dl.Action(ctx, clientID, action, 1700); err != nil {
			t.Fatalf("recovery %s: %v", action.Action, err)
		}
	}

	completedTask, _ := qDB.GetTask(ctx, sums[0].ID)
	if completedTask.State != "completed" || completedTask.Result == nil || completedTask.Result.FilePath != "C:/Flow/recov.mp4" {
		t.Fatalf("expected task completed via recovery, got %#v", completedTask)
	}
	var until int64
	if err := database.QueryRowContext(ctx, "SELECT value FROM application_metadata WHERE key=?", nextDispatchKey).Scan(&until); err != nil || until < 1700+90_000 || until > 1700+120_000 {
		t.Fatal("invalid deadline after download recovery", until, err)
	}

	// Queue must be paused before preparing completed take revision.
	if _, err := revStore.Prepare(ctx, sums[0].ID, TakeRevisionSubmission{
		RequestID:        uuid.NewString(),
		ExpectedRevision: completedTask.Revision,
		Original:         batches.OriginalPrompts{ImagePrompt: "Foto", VideoPrompt: "Nova dir. Nova fala", Copy: "Nova fala"},
	}, true, false, 1800); err != nil {
		t.Fatalf("prepare+approve completed revision: %v", err)
	}
}
