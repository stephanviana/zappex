package batches

import (
	"context"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

func TestStableImportIDParity(t *testing.T) {
	id, err := StableImportID([]string{"flow-dispatch-v1", "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"})
	if err != nil {
		t.Fatalf("stable import id: %v", err)
	}
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("expected valid UUID string, got %q: %v", id, err)
	}
	if id[14] != '8' || id[19] != '8' {
		t.Fatalf("expected Node stableImportId v8 markers at indices 14 and 19, got %q", id)
	}
}

func TestBatchLifecycleAndPauseGuard(t *testing.T) {
	ctx := context.Background()
	database, err := db.OpenReadWrite(ctx, filepath.Join(t.TempDir(), "batches.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	clientID := uuid.NewString()
	if _, err := database.ExecContext(ctx,
		`INSERT INTO clients (id, extension_id, public_key, fingerprint, authorized_at) VALUES (?, 'flow-browser', '{}', 'fp1', 1000)`,
		clientID,
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}
	if _, err := database.ExecContext(ctx, `INSERT INTO queue_controls (client_id, running, operator_paused) VALUES (?, 0, 1)`, clientID); err != nil {
		t.Fatalf("insert queue control: %v", err)
	}

	store := NewBatchStore(database)
	batchID := uuid.NewString()
	prep, err := store.Prepare(ctx, clientID, BatchDraft{ID: batchID, Name: "Lote Teste", Mode: "new-project"}, 1000)
	if err != nil {
		t.Fatalf("prepare batch: %v", err)
	}
	if prep.Batch.Status != "draft" || prep.Batch.Revision != 0 {
		t.Fatalf("unexpected initial batch: %#v", prep)
	}

	// Claim while paused returns empty AttemptID and leaves status='draft'.
	pausedClaim, err := store.ClaimCreation(ctx, clientID, batchID, 0, 2000)
	if err != nil {
		t.Fatalf("paused claim: %v", err)
	}
	if pausedClaim.AttemptID != "" || pausedClaim.Batch.Status != "draft" {
		t.Fatalf("expected empty claim when paused, got %#v", pausedClaim)
	}

	// Enable queue running -> claim acquires attemptId.
	if _, err := database.ExecContext(ctx, `UPDATE queue_controls SET running=1, operator_paused=0 WHERE client_id=?`, clientID); err != nil {
		t.Fatalf("enable queue: %v", err)
	}
	claim, err := store.ClaimCreation(ctx, clientID, batchID, 0, 3000)
	if err != nil || claim.AttemptID == "" || claim.Batch.Status != "creating" {
		t.Fatalf("expected active claim, got %#v err=%v", claim, err)
	}

	projectID := uuid.NewString()
	settled, err := store.SettleCreation(ctx, clientID, BatchAction{
		Action:       "settle",
		ID:           batchID,
		AttemptID:    claim.AttemptID,
		Outcome:      "ready",
		ProjectID:    projectID,
		ProjectTitle: "Projeto X",
	}, 4000)
	if err != nil || settled.Batch.Status != "ready" || settled.Batch.ProjectID == nil || *settled.Batch.ProjectID != projectID {
		t.Fatalf("unexpected settled batch: %#v err=%v", settled, err)
	}
}

func TestDispatchInsertAndValidation(t *testing.T) {
	ctx := context.Background()
	database, err := db.OpenReadWrite(ctx, filepath.Join(t.TempDir(), "dispatch.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	clientID := uuid.NewString()
	if _, err := database.ExecContext(ctx,
		`INSERT INTO clients (id, extension_id, public_key, fingerprint, authorized_at) VALUES (?, 'flow-browser', '{}', 'fp2', 1000)`,
		clientID,
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}

	dStore := NewDispatchStore(database)
	cmd := DispatchCommand{
		Version:  1,
		ID:       uuid.NewString(),
		ClientID: clientID,
		Name:     "Pedido #1",
		Source:   "managed",
		Manifest: ImportManifest{
			Version: 1,
			ID:      uuid.NewString(),
			Tasks: []ImportTake{
				{
					ID:         uuid.NewString(),
					Product:    "Produto A",
					Video:      "factory · 1",
					Take:       "gancho",
					Reference:  "mat1.png",
					Original:   OriginalPrompts{ImagePrompt: "Foto", VideoPrompt: "Movimento", Copy: "Fala"},
					ImageModel: "BELUGA_THINKING_MED",
					VideoModel: "veo_3_1_i2v_lite",
					Aspect:     "9:16",
				},
			},
		},
		References: []ApprovedReference{
			{Path: "mat1.png", SHA256: "0000000000000000000000000000000000000000000000000000000000000000", Size: 1024},
		},
		Authorization: DispatchAuthorization{
			ApprovedAt:       1000,
			ExpiresAt:        86_401_000,
			ImageGenerations: 1,
			VideoGenerations: 1,
		},
	}

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	stored, err := InsertTx(ctx, tx, cmd, "pending", "Aguardando", 1000)
	if err != nil {
		t.Fatalf("insert tx: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	list, err := dStore.ListOpenForClient(ctx, clientID)
	if err != nil || len(list) != 1 || list[0].Command.ID != stored.ID {
		t.Fatalf("unexpected open dispatch list: %#v err=%v", list, err)
	}

	// Update blocked -> works; queued cannot revert to pending.
	if _, err := dStore.Update(ctx, clientID, DispatchUpdate{ID: stored.ID, State: "queued", Message: "Na fila"}); err != nil {
		t.Fatalf("update queued: %v", err)
	}
	if _, err := dStore.Update(ctx, clientID, DispatchUpdate{ID: stored.ID, State: "pending", Message: "Back"}); err == nil {
		t.Fatal("expected regression from queued to pending to fail")
	} else if _, ok := security.AsCodedError(err); !ok {
		t.Fatalf("expected coded error, got %v", err)
	}
}
