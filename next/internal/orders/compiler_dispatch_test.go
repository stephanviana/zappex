package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

func minimalPNGBytes() []byte {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 0x90, 0x77, 0x53, 0xde}
}

func setupModularLibrary(t *testing.T) (*library.Store, []library.CatalogueEntry) {
	t.Helper()
	libDir := filepath.Join(t.TempDir(), "biblioteca")
	store, err := library.NewStore(libDir)
	if err != nil {
		t.Fatalf("new lib store: %v", err)
	}
	sampleAnim := "```text\nShot {{duracao_segundos}}s vertical. Dialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage.\n```"
	cloneAnim := "```text\nShot {{duracao_segundos}}s. {{direcao}} Dialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage.\n```"
	files := library.EmptyModules()
	files["base.md"] = library.BaseDocumentText(map[string]string{
		"common": "Regras gerais de produção de vídeo vertical.",
		"copy":   "Copy natural e persuasiva em português brasileiro.",
		"image":  "Enquadramento vertical 9:16 com iluminação limpa.",
		"animation": strings.Join([]string{
			"## Fábrica — gancho\n\n" + sampleAnim,
			"## Esteira inclinada — gancho\n\n" + sampleAnim,
			"## Fábrica Trio — gancho\n\n" + sampleAnim,
			"## Fábrica Cascata — gancho\n\n" + sampleAnim,
			"## Vendedora — apresentacao\n\n" + sampleAnim,
			"## POV — mao segurando produto\n\n" + sampleAnim,
			"## Clonagem — direcao\n\n" + cloneAnim,
		}, "\n\n"),
	})
	for _, id := range library.BuiltinFormatIDs {
		files["formatos/"+id+".md"] = "# " + library.BuiltinFormatLabels[id] + "\nRegras detalhadas do formato."
	}
	if err := library.WriteDraft(libDir, files); err != nil {
		t.Fatalf("write draft: %v", err)
	}
	cat, err := store.Catalogue()
	if err != nil {
		t.Fatalf("catalogue: %v", err)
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

	// Fix full-pov and publish + execute atomically.
	badPub.Products[0].Variations[1].PresenterImage = nil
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
	if !strings.Contains(tasks[0].Original.VideoPrompt, `Shot 8s vertical. Dialogue: "Gancho 1"`) || !strings.Contains(tasks[0].Original.ImagePrompt, `"negative_prompt":"blur"`) {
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
	// Closing the now-pending (0 queue_tasks) dispatch should mark closure without removing body.
	closedRev, err := CloseDispatch(ctx, dbPath, clients, created.ID, dispatchID, resumed.ReviewHash, resumed.PreparationHash, "Fechado no teste", 8000)
	if err != nil || closedRev.Closure == nil || closedRev.Closable {
		t.Fatalf("close dispatch failed: %#v err=%v", closedRev, err)
	}
}

func TestClonePreserveCopyValidation(t *testing.T) {
	store, _ := setupModularLibrary(t)
	files, _, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	rev := library.Revision{Revision: "rev1", Files: files}
	prodID := uuid.NewString()
	refMatID := uuid.NewString()
	vidMatID := uuid.NewString()
	order := Summary{
		ID:                  uuid.NewString(),
		Number:              1,
		Name:                "Clone Test",
		EffectiveImageModel: DefaultImageModel,
		VideoModel:          DefaultOrderVideoModel,
		Materials: []materials.Material{
			{ID: refMatID, Name: "ref.png", MIME: "image/png", Size: 100, SHA256: strings.Repeat("a", 64), Available: true},
		},
		ProductItems: []OrderProduct{
			{
				ID:          prodID,
				Name:        "Produto Clone",
				ReferenceID: refMatID,
				Groups: []OrderGroup{
					{ID: uuid.NewString(), Format: "clone", Count: 2, VideoReferenceID: vidMatID, CloneMode: "preserve-copy"},
				},
			},
		},
	}
	plan, err := PlanVariations(order)
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan clone: %v", err)
	}
	scenePlan := &CloneScenePlan{
		Scenes: []CloneScene{
			{ID: "s1", Image: CreativeImage{Prompt: "Cena 1", AspectRatio: "9:16"}},
			{ID: "s2", Image: CreativeImage{Prompt: "Cena 2", AspectRatio: "9:16"}},
		},
		Takes: CloneTakeScenes{Hook: "s1", Body: "s2", CTA: "s1"},
	}
	pub := OrderPublication{
		LeaseID:         uuid.NewString(),
		LibraryRevision: "rev1",
		Products: []PreparedProduct{
			{
				ID: prodID,
				Variations: []PreparedVariation{
					{
						ID:     plan[0].ID,
						Name:   plan[0].Name,
						Format: "clone",
						CloneVideo: &CloneVideoPlan{
							MaterialID: vidMatID,
							Mode:       "preserve-copy",
							ScenePlan:  scenePlan,
							Transcript: &TakeCopy{Hook: "Fala A!", Body: "Fala B!", CTA: "Fala C!"},
							Analysis:   "Análise das cenas 1 e 2",
							Directions: TakeCopy{Hook: "D1", Body: "D2", CTA: "D3"},
						},
						Copy: TakeCopy{Hook: "Fala A!", Body: "Fala B!", CTA: "Fala C!"},
					},
					{
						ID:     plan[1].ID,
						Name:   plan[1].Name,
						Format: "clone",
						CloneVideo: &CloneVideoPlan{
							MaterialID: vidMatID,
							Mode:       "preserve-copy",
							ScenePlan:  scenePlan,
							Transcript: &TakeCopy{Hook: "Fala A!", Body: "Fala B!", CTA: "Fala C!"},
							Analysis:   "Análise v2",
							Directions: TakeCopy{Hook: "D1", Body: "D2", CTA: "D3"},
						},
						Copy: TakeCopy{Hook: "Fala DIFERENTE", Body: "Fala B!", CTA: "Fala C!"},
					},
				},
			},
		},
	}
	if _, err := CompileDispatchChunks(order, pub, rev, uuid.NewString(), 1000); err == nil {
		t.Fatal("expected transcript vs copy mismatch in preserve-copy to fail")
	}

	pub.Products[0].Variations[1].Copy.Hook = "  Fala   A! "
	if _, err := CompileDispatchChunks(order, pub, rev, uuid.NewString(), 1000); err == nil {
		t.Fatal("preserve-copy accepted changed whitespace")
	}
	pub.Products[0].Variations[1].Copy.Hook = "Fala A!"
	cmds, err := CompileDispatchChunks(order, pub, rev, uuid.NewString(), 1000)
	if err != nil {
		t.Fatalf("expected exact preserve-copy to succeed, got: %v", err)
	}
	// Each variation has s1 (hook), s2 (body), s1 (cta -> reuses hook!) = 2 images per variation = 4 total.
	if cmds[0].Authorization.ImageGenerations != 4 || cmds[0].Authorization.VideoGenerations != 6 {
		t.Fatalf("unexpected clone counts: %#v", cmds[0].Authorization)
	}
	if cmds[0].Manifest.Tasks[2].ReuseImageFrom != cmds[0].Manifest.Tasks[0].ID {
		t.Fatalf("expected CTA reuse of Hook take on repeated scene s1")
	}
}
