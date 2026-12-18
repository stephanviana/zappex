package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

func TestDiagnosticsMonitorTakeReviewAndModelReplacement(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "diag.sqlite")
	matDir := filepath.Join(tempDir, "materials")

	rwDB, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	mat, err := materials.Import(ctx, rwDB, matDir, bytes.NewReader(minimalPNGBytes()), "ref.png")
	if err != nil {
		t.Fatalf("import ref: %v", err)
	}
	clientID := uuid.NewString()
	if _, err := rwDB.ExecContext(ctx,
		`INSERT INTO clients (id, extension_id, public_key, fingerprint, authorized_at) VALUES (?, 'flow-browser', '{}', ?, 1000)`,
		clientID, "fp-"+clientID[:8],
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}
	if _, err := rwDB.ExecContext(ctx,
		`INSERT INTO queue_controls (client_id, running, operator_paused) VALUES (?, 0, 1)`,
		clientID,
	); err != nil {
		t.Fatalf("insert controls: %v", err)
	}
	clients := security.NewClientStore(rwDB)
	rwDB.Close()

	libStore, cat := setupModularLibrary(t)
	prodID := uuid.NewString()
	created, err := Create(ctx, dbPath, OrderDraft{
		ID:         uuid.NewString(),
		Name:       "Diag Order",
		ImageModel: DefaultImageModel,
		VideoModel: DefaultOrderVideoModel,
		Products: []OrderProduct{
			{
				ID:          prodID,
				Name:        "Creme",
				Materials:   []string{mat.ID},
				ReferenceID: mat.ID,
				Groups:      []OrderGroup{{ID: uuid.NewString(), Format: "full-pov", Count: 1}},
			},
		},
	}, cat)
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	// Reload RW DB to pass active ClientStore.
	rwDB2, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer rwDB2.Close()
	clients = security.NewClientStore(rwDB2)

	now := time.Now().UnixMilli()
	claim, err := Claim(ctx, dbPath, libStore, created.ID, "agent-1", false, now)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claim.Order.Lease == nil || claim.Order.Lease.Worker != "agent-1" {
		t.Fatalf("expected active lease in Claim result, got %#v", claim.Order.Lease)
	}
	plan, _ := PlanVariations(created)
	_, err = Publish(ctx, dbPath, libStore, clients, created.ID, OrderPublication{
		LeaseID:         claim.LeaseID,
		LibraryRevision: "bad-revision",
	}, now+100)
	if err == nil {
		t.Fatal("expected bad revision to fail")
	}
	libCtx, err := Context(ctx, dbPath, libStore, created.ID, claim.LeaseID, now+150)
	if err != nil {
		t.Fatalf("context: %v", err)
	}

	dispatched, err := Publish(ctx, dbPath, libStore, clients, created.ID, OrderPublication{
		LeaseID:         claim.LeaseID,
		LibraryRevision: libCtx.Revision,
		Products: []PreparedProduct{
			{
				ID: prodID,
				Variations: []PreparedVariation{
					{
						ID:        plan[0].ID,
						Name:      plan[0].Name,
						Format:    "full-pov",
						HookImage: &CreativeImage{Prompt: "Produto na mão", AspectRatio: "9:16"},
						Copy:      TakeCopy{Hook: "Olha isso", Body: "Super leve", CTA: "Compre agora"},
					},
				},
			},
		},
		Execution: &OrderExecutionInput{ClientID: clientID, UserAuthorized: true},
	}, now+200)
	if err != nil {
		t.Fatalf("publish+execute: %v", err)
	}

	// Replace image model while paused and before any tasks start.
	if dispatched.PreparationHash == nil {
		t.Fatal("missing preparation hash")
	}
	if _, err := ReplaceOrderImageModel(ctx, dbPath, dispatched.ID, ModelReplacementRequest{
		RequestID: uuid.NewString(), ImageModel: "HARBOR_SEAL", UserAuthorized: true, PreparationHash: strings.Repeat("0", 64),
	}, 2499); err == nil {
		t.Fatal("stale preparation accepted")
	}
	var originalDispatch string
	if err := rwDB2.QueryRow("SELECT body FROM dispatch_commands WHERE id=?", dispatched.Dispatches[0].ID).Scan(&originalDispatch); err != nil {
		t.Fatal(err)
	}
	repRes, err := ReplaceOrderImageModel(ctx, dbPath, dispatched.ID, ModelReplacementRequest{
		PreparationHash: *dispatched.PreparationHash,
		RequestID:       uuid.NewString(),
		ImageModel:      "HARBOR_SEAL",
		UserAuthorized:  true,
	}, 2500)
	if err != nil || repRes.ImageModel != "HARBOR_SEAL" {
		t.Fatalf("replace image model failed: %#v err=%v", repRes, err)
	}

	var preservedDispatch, currentDispatch string
	_ = rwDB2.QueryRow("SELECT body FROM dispatch_commands WHERE id=?", dispatched.Dispatches[0].ID).Scan(&preservedDispatch)
	_ = rwDB2.QueryRow("SELECT body FROM dispatch_current_commands WHERE id=?", dispatched.Dispatches[0].ID).Scan(&currentDispatch)
	if preservedDispatch != originalDispatch || preservedDispatch == currentDispatch {
		t.Fatal("dispatch versioning failed")
	}
	again, err := ReplaceOrderImageModel(ctx, dbPath, dispatched.ID, ModelReplacementRequest{PreparationHash: *dispatched.PreparationHash, RequestID: repRes.ID, ImageModel: "HARBOR_SEAL", UserAuthorized: true}, 2501)
	if err != nil || again.ID != repRes.ID {
		t.Fatal(again, err)
	}
	// Enqueue one fake task linked to the dispatch batch to inspect Diagnostics, Monitor, and ReviewTake.
	var batchID string
	_ = rwDB2.QueryRowContext(ctx, `SELECT batch_id FROM order_dispatches WHERE order_id=?`, dispatched.ID).Scan(&batchID)
	projID := uuid.NewString()
	_, _ = rwDB2.ExecContext(ctx,
		`INSERT INTO flow_batches (id, client_id, name, mode, status, project_id, revision, created_at, updated_at)
		 VALUES (?, ?, 'Batch D', 'new-project', 'ready', ?, 1, 2600, 2600)`,
		batchID, clientID, projID,
	)

	qDB := queue.NewQueueDatabase(rwDB2)
	qMut := queue.NewQueueMutations(qDB)
	sums, err := qMut.EnqueueApproved(ctx, clientID, uuid.NewString(), []queue.TaskInput{
		{
			TaskKey:     uuid.NewString(),
			Product:     "Creme",
			Video:       "full-pov · #1",
			Format:      "9:16",
			Take:        "gancho",
			References:  []any{},
			Original:    batches.OriginalPrompts{ImagePrompt: "Foto ref", VideoPrompt: "Video dir", Copy: "Olha isso"},
			Executor:    "google-flow",
			MaxAttempts: 1,
			Flow: &queue.FlowSettings{
				BatchID:         batchID,
				ProjectID:       projID,
				ImageModel:      "HARBOR_SEAL",
				VideoModel:      DefaultOrderVideoModel,
				Aspect:          "9:16",
				Driver:          "browser-ui",
				MaxVideoCredits: 25,
				Reference: queue.FlowReference{
					AssetID: uuid.NewString(),
					Name:    "ref.png",
					MIME:    "image/png",
					Bytes:   int64(len(minimalPNGBytes())),
					SHA256:  strings.Repeat("a", 64),
				},
				Approval: queue.FlowApproval{ApprovedAt: 2600, ImageGenerations: 1, VideoGenerations: 1},
			},
		},
	}, 2700)
	if err != nil {
		t.Fatalf("enqueue task: %v", err)
	}

	diag, err := OrderDiagnostic(ctx, dbPath, clients, dispatched.ID, 2800)
	if err != nil || len(diag.Tasks) != 1 || diag.Tasks[0].Task.ID != sums[0].ID {
		t.Fatalf("order diagnostic: %#v err=%v", diag, err)
	}

	mon, err := Monitor(ctx, dbPath, clients, func(string) bool { return false }, dispatched.ID, 2900)
	if err != nil || mon.Status != "executor_disconnected" || mon.Reason != "executor_disconnected" {
		t.Fatalf("expected disconnected monitor snapshot, got %#v err=%v", mon, err)
	}
	mon, err = Monitor(ctx, dbPath, clients, func(string) bool { return true }, dispatched.ID, 2901)
	if err != nil || mon.Status != "paused" {
		t.Fatal("paused status lost", mon, err)
	}

	revTake, err := ReviewTake(ctx, dbPath, libStore, sums[0].ID)
	if err != nil || revTake.OrderID != dispatched.ID || len(revTake.Instructions) == 0 {
		t.Fatalf("review take: %#v err=%v", revTake, err)
	}
}
