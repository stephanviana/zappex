package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"flashflow/internal/batches"
	"flashflow/internal/db"
	"flashflow/internal/library"
	"flashflow/internal/materials"
	"flashflow/internal/queue"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

func minimalPNGBytes() []byte {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 0x90, 0x77, 0x53, 0xde}
}

func setupModularLibrary(t *testing.T) (*library.Store, []library.CatalogueEntry) {
	t.Helper()
	libDir := filepath.Join(t.TempDir(), "biblioteca")
	files := map[string]string{"base.md": "Regras livres.", "formatos/factory.md": "# Fábrica", "formatos/full-pov.md": "# Full POV", "formatos/clone.md": "# Clonagem"}
	if err := library.WriteDraft(libDir, files); err != nil {
		t.Fatal(err)
	}
	store := &library.Store{Root: libDir}
	cat, err := library.MarkdownCatalogue(files)
	if err != nil {
		t.Fatal(err)
	}
	return store, cat
}

func setupAuthorizedExecutor(t *testing.T, dbPath string) (*security.ClientStore, string) {
	t.Helper()
	ctx := context.Background()
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	clientID := uuid.NewString()
	if _, err := database.ExecContext(ctx,
		`INSERT INTO clients (id, extension_id, public_key, fingerprint, authorized_at) VALUES (?, 'flow-browser', '{}', ?, 1000)`,
		clientID, "fp-"+clientID[:8],
	); err != nil {
		t.Fatalf("insert client: %v", err)
	}
	return security.NewClientStore(database), clientID
}

func TestCompilerAndDispatchFullLifecycle(t *testing.T) {
	t.Run("pending", func(t *testing.T) { verifyDispatchLifecycle(t, false) })
	t.Run("uncertain project", func(t *testing.T) { verifyDispatchLifecycle(t, true) })
}
func verifyDispatchLifecycle(t *testing.T, uncertain bool) {
	ctx := context.Background()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "app.sqlite")
	matDir := filepath.Join(tempDir, "materials")

	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	mat, err := materials.Import(ctx, database, matDir, bytes.NewReader(minimalPNGBytes()), "produto.png")
	if err != nil {
		t.Fatalf("import png: %v", err)
	}
	database.Close()

	libStore, cat := setupModularLibrary(t)
	clients, clientID := setupAuthorizedExecutor(t, dbPath)
	defer func() {
		database2, _ := db.OpenReadOnly(dbPath)
		if database2 != nil {
			database2.Close()
		}
	}()
	// Re-create ClientStore bound to an active ReadWrite handle for helper calls inside test.
	rwDB, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("reopen rw db: %v", err)
	}
	defer rwDB.Close()
	clients = security.NewClientStore(rwDB)

	prodID := uuid.NewString()
	draft := OrderDraft{
		ID:         uuid.NewString(),
		Name:       "Campanha Stage 3",
		ImageModel: DefaultImageModel,
		VideoModel: DefaultOrderVideoModel,
		Products: []OrderProduct{
			{
				ID:          prodID,
				Name:        "Sérum Facial",
				Information: "Sérum vitamina C 30ml",
				Materials:   []string{mat.ID},
				ReferenceID: mat.ID,
				Groups: []OrderGroup{
					{ID: uuid.NewString(), Format: "factory", Count: 1},
					{ID: uuid.NewString(), Format: "full-pov", Count: 1},
				},
			},
		},
	}
	created, err := Create(ctx, dbPath, draft, cat)
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	// Claim should auto-publish local library draft revision.
	claim, err := Claim(ctx, dbPath, libStore, created.ID, "codex-agent", false, 2000)
	if err != nil || claim.LeaseID == "" {
		t.Fatalf("claim failed: %#v err=%v", claim, err)
	}
	if _, err := Heartbeat(ctx, dbPath, created.ID, claim.LeaseID, 3000); err != nil {
		t.Fatalf("heartbeat failed: %v", err)
	}
	libCtx, err := Context(ctx, dbPath, libStore, created.ID, claim.LeaseID, 4000)
	if err != nil || libCtx.Revision == "" || len(libCtx.Instructions) == 0 {
		t.Fatalf("context failed: %#v err=%v", libCtx, err)
	}

	plan, err := PlanVariations(created)
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan variations: %#v err=%v", plan, err)
	}

	// Verify full-pov rejecting presenterImage before publishing valid payload.
	badPub := OrderPublication{
		LeaseID:         claim.LeaseID,
		LibraryRevision: libCtx.Revision,
		Products: []PreparedProduct{
			{
				ID: prodID,
				Variations: []PreparedVariation{
					{
						ID:             plan[0].ID,
						Name:           plan[0].Name,
						Format:         "factory",
						HookImage:      &CreativeImage{Prompt: "Hook img", NegativePrompt: "blur", AspectRatio: "9:16"},
						PresenterImage: &CreativeImage{Prompt: "Body img", NegativePrompt: "", AspectRatio: "9:16"},
						Copy:           TakeCopy{Hook: "Gancho 1", Body: "Corpo 1", CTA: "CTA 1"},
					},
					{
						ID:             plan[1].ID,
						Name:           plan[1].Name,
						Format:         "full-pov",
						HookImage:      &CreativeImage{Prompt: "POV único", NegativePrompt: "", AspectRatio: "9:16"},
						PresenterImage: &CreativeImage{Prompt: "proibido", AspectRatio: "9:16"},
						Copy:           TakeCopy{Hook: "H2", Body: "B2", CTA: "C2"},
					},
				},
			},
		},
	}
	if _, err := Publish(ctx, dbPath, libStore, clients, created.ID, badPub, 5000); err == nil {
		t.Fatal("expected full-pov with presenterImage to fail validation")
	}

	// Replace the rejected template payload with final agent-authored scenes.
	for i := range badPub.Products[0].Variations {
		v := &badPub.Products[0].Variations[i]
		v.HookImage = nil
		v.PresenterImage = nil
		v.Copy = TakeCopy{}
		v.Scenes = sceneFixture()
		if i == 0 {
			v.Scenes[1].ReuseImageFrom = ""
			v.Scenes[1].ImagePrompt = "Body img"
			v.Scenes[2].ReuseImageFrom = "body"
		}
	}
	badPub.Execution = &OrderExecutionInput{ClientID: clientID, UserAuthorized: true}
	dispatched, err := Publish(ctx, dbPath, libStore, clients, created.ID, badPub, 6000)
	if err != nil {
		t.Fatalf("publish + execute failed: %v", err)
	}
	if dispatched.State != "dispatched" || len(dispatched.Dispatches) != 1 {
		t.Fatalf("unexpected dispatched summary: %#v", dispatched)
	}

	// Verify compiled manifest reuse wiring in dispatch_commands.
	dStore := batches.NewDispatchStore(rwDB)
	recs, err := dStore.ListOpenForClient(ctx, clientID)
	if err != nil || len(recs) != 1 {
		t.Fatalf("list open dispatches: %#v err=%v", recs, err)
	}
	tasks := recs[0].Command.Manifest.Tasks
	if tasks[0].Original.VideoPrompt != "Fala Gancho" || tasks[0].Original.ImagePrompt != "Imagem" {
		t.Fatal(tasks[0].Original)
	}
	if len(tasks) != 6 {
		t.Fatalf("expected 6 takes across 2 variations, got %d", len(tasks))
	}
	if tasks[2].ReuseImageFrom != tasks[1].ID {
		t.Fatalf("expected factory CTA to reuse Body take %s, got %s", tasks[1].ID, tasks[2].ReuseImageFrom)
	}
	if tasks[4].ReuseImageFrom != tasks[3].ID || tasks[5].ReuseImageFrom != tasks[3].ID {
		t.Fatalf("expected full-pov Body & CTA to reuse Hook take %s", tasks[3].ID)
	}
	if recs[0].Command.Authorization.ImageGenerations != 3 || recs[0].Command.Authorization.VideoGenerations != 6 {
		t.Fatalf("unexpected generation counts: %#v", recs[0].Command.Authorization)
	}

	// Test pre-send blocked dispatch review & resume + closure.
	dispatchID := recs[0].Command.ID
	if _, err := dStore.Update(ctx, clientID, batches.DispatchUpdate{
		ID:      dispatchID,
		State:   "blocked",
		Message: "Falha antes do envio",
		Failure: &batches.DispatchFailure{Stage: "project-creation", Code: "project_creation_not_sent", Sent: false},
	}); err != nil {
		t.Fatalf("block dispatch: %v", err)
	}

	rev, err := ReviewDispatch(ctx, dbPath, clients, created.ID, dispatchID)
	if err != nil || !rev.Resumable || !rev.Closable {
		t.Fatalf("expected resumable+closable blocked review, got %#v err=%v", rev, err)
	}
	resumed, err := ResumeDispatch(ctx, dbPath, clients, created.ID, dispatchID, rev.ReviewHash, rev.PreparationHash, 7000)
	if err != nil || resumed.State != "pending" {
		t.Fatalf("resume failed: %#v err=%v", resumed, err)
	}
	q := queue.NewQueueDatabase(rwDB)
	mut := queue.NewQueueMutations(q)
	var batchID string
	if uncertain {
		if err := rwDB.QueryRowContext(ctx, "SELECT batch_id FROM order_dispatches WHERE dispatch_id=?", dispatchID).Scan(&batchID); err != nil {
			t.Fatal(err)
		}
		if _, err := mut.Control(ctx, clientID, "start", true); err != nil {
			t.Fatal(err)
		}
		store := batches.NewBatchStore(rwDB)
		prep, err := store.Prepare(ctx, clientID, batches.BatchDraft{ID: batchID, Name: "Tentativa", Mode: "new-project"}, 7100)
		if err != nil {
			t.Fatal(err)
		}
		claim, err := store.ClaimCreation(ctx, clientID, batchID, prep.Batch.Revision, 7200)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.SettleCreation(ctx, clientID, batches.BatchAction{ID: batchID, AttemptID: claim.AttemptID, Outcome: "uncertain"}, 7300); err != nil {
			t.Fatal(err)
		}
		if _, err := dStore.Update(ctx, clientID, batches.DispatchUpdate{ID: dispatchID, State: "blocked", Failure: &batches.DispatchFailure{Stage: "project-creation", Code: "project_creation_unknown", Sent: true}}); err != nil {
			t.Fatal(err)
		}
		snap, err := queue.NewQueueRepository(q).Snapshot(ctx, clientID)
		if err != nil || !snap.OperatorPaused || !snap.BlockedByReview || len(snap.ProjectReviews) != 1 || snap.ProjectReviews[0].OrderID != created.ID {
			t.Fatal(err, snap)
		}
		if _, err := mut.Control(ctx, clientID, "start", true); err == nil {
			t.Fatal("unreviewed project")
		}
		resumed, err = ReviewDispatch(ctx, dbPath, clients, created.ID, dispatchID)
		if err != nil || resumed.Resumable || !resumed.Closable {
			t.Fatal(err, resumed)
		}
	}
	// Closing preserves the group and its creation history.
	closedRev, err := CloseDispatch(ctx, dbPath, clients, created.ID, dispatchID, resumed.ReviewHash, resumed.PreparationHash, "Fechado no teste", 8000)
	if err != nil || closedRev.Closure == nil || closedRev.Closable {
		t.Fatalf("close dispatch failed: %#v err=%v", closedRev, err)
	}
	if uncertain {
		snap, err := queue.NewQueueRepository(q).Snapshot(ctx, clientID)
		if err != nil || !snap.OperatorPaused || snap.BlockedByReview || snap.Running {
			t.Fatal(err, snap)
		}
		if running, err := mut.Control(ctx, clientID, "start", true); err != nil || !running {
			t.Fatal("closed group still blocks other work", err)
		}
		var status string
		if err := rwDB.QueryRowContext(ctx, "SELECT status FROM flow_batches WHERE id=? AND creation_attempt_id IS NOT NULL", batchID).Scan(&status); err != nil || status != "uncertain" {
			t.Fatal(err, status)
		}
	}
}

func sceneFixture() []Scene {
	return []Scene{
		{ID: "hook", ImagePrompt: "Imagem", Copy: "Gancho", VideoPrompt: "Fala Gancho"},
		{ID: "body", ReuseImageFrom: "hook", Copy: "Corpo", VideoPrompt: "Fala Corpo"},
		{ID: "cta", ReuseImageFrom: "hook", Copy: "Compre", VideoPrompt: "Fala Compre"},
	}
}
