package orders

import (
	"context"
	"flashflow/internal/db"
	"flashflow/internal/library"
	"flashflow/internal/materials"
	"flashflow/internal/security"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMarkdownOrderFrozenPreparation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	path := filepath.Join(root, "app.sqlite")
	rules := filepath.Join(root, "rules")
	files := map[string]string{"base.md": "Regras gerais livres.", "formatos/novo.md": "# Novo formato\nUse a mesma imagem."}
	if err := library.WriteDraft(rules, files); err != nil {
		t.Fatal(err)
	}
	img, _ := seedMaterials(t, path, filepath.Join(root, "materials"))
	cat, err := library.MarkdownCatalogue(files)
	if err != nil {
		t.Fatal(err)
	}
	productID := uuid.NewString()
	draft := OrderDraft{PreparationMode: AgentPreparation, ID: uuid.NewString(), Name: "Markdown", Products: []OrderProduct{{ID: productID, Name: "Produto", ReferenceID: img.ID, Materials: []string{img.ID}, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "novo", Count: 2}}}}}
	order, err := Create(ctx, path, draft, cat)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(rules, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(rules, 0700)
	now := time.Now().UnixMilli()
	store := &library.Store{Root: rules}
	lease, err := Claim(ctx, path, store, order.ID, "test", false, now)
	if err != nil {
		t.Fatal(err)
	}
	capture, err := Context(ctx, path, store, order.ID, lease.LeaseID, now)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(rules)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	os.Chmod(rules, 0700)
	files["formatos/novo.md"] = "# Novo\nInstruções alteradas."
	if err := library.WriteDraft(rules, files); err != nil {
		t.Fatal(err)
	}
	again, err := Context(ctx, path, store, order.ID, lease.LeaseID, now)
	if err != nil || again.Rules != capture.Rules {
		t.Fatal("capture changed", err)
	}
	plan, _ := PlanVariations(lease.Order)
	variations := []PreparedVariation{}
	for _, v := range plan {
		variations = append(variations, PreparedVariation{ID: v.ID, Format: v.Format, Name: v.Name, Scenes: []Scene{
			{ID: "hook", ImagePrompt: "Fotografia exata", Copy: "Gancho", VideoPrompt: "Exato: Gancho"},
			{ID: "body", ReuseImageFrom: "hook", Copy: "Corpo", VideoPrompt: "Exato: Corpo"},
			{ID: "cta", ReuseImageFrom: "hook", Copy: "Compre", VideoPrompt: "Exato: Compre"},
		}})
	}
	pub := OrderPublication{LeaseID: lease.LeaseID, LibraryRevision: capture.Revision, Products: []PreparedProduct{{ID: productID, Variations: variations}}}
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	clients := security.NewClientStore(database)
	bad := pub
	bad.LibraryRevision = "invalid"
	if _, err := Publish(ctx, path, store, clients, order.ID, bad, now); err == nil {
		t.Fatal("wrong capture accepted")
	}
	if _, err := Publish(ctx, path, store, clients, order.ID, pub, now); err != nil {
		t.Fatal(err)
	}
	_, client := setupAuthorizedExecutor(t, path)
	approved, err := Approve(ctx, path, nil, clients, order.ID, client, now)
	if err != nil {
		t.Fatal(err)
	}
	if approved.GenerationCounts.Images != 2 || approved.GenerationCounts.Videos != 6 {
		t.Fatal(approved.GenerationCounts)
	}
	var raw string
	if err := database.QueryRowContext(ctx, "SELECT preparation FROM production_orders WHERE id=?", order.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	commands, err := approvedCommands(approved, raw, nil, client, now)
	if err != nil {
		t.Fatal(err)
	}
	takes := commands[0].Manifest.Tasks
	if takes[0].Original.VideoPrompt != "Exato: Gancho" || takes[2].ReuseImageFrom != takes[0].ID {
		t.Fatal(takes)
	}
	saved, err := CapturedRevision(ctx, path, nil, capture.Revision)
	if err != nil || saved.Files["formatos/novo.md"] != "# Novo formato\nUse a mesma imagem." {
		t.Fatal("snapshot unavailable", err)
	}
	// A fresh order sees the new text, while the existing capture remains immutable.
	draft.ID = uuid.NewString()
	fresh, err := Create(ctx, path, draft, cat)
	if err != nil {
		t.Fatal(err)
	}
	freshLease, err := Claim(ctx, path, store, fresh.ID, "test", false, now)
	if err != nil {
		t.Fatal(err)
	}
	freshCtx, err := Context(ctx, path, store, fresh.ID, freshLease.LeaseID, now)
	if err != nil || freshCtx.Revision == capture.Revision {
		t.Fatal("new capture missing", err)
	}
}

func TestAgentSceneAndCloneValidation(t *testing.T) {
	planned := VariationPlanItem{ID: uuid.NewString(), Format: "clone", VideoReferenceID: uuid.NewString(), CloneMode: "preserve-copy"}
	scenes := []Scene{{ID: "hook", ImagePrompt: "foto", Copy: "A", VideoPrompt: "A"}, {ID: "body", ReuseImageFrom: "hook", Copy: "B", VideoPrompt: "B"}, {ID: "cta", ReuseImageFrom: "hook", Copy: "C", VideoPrompt: "C"}}
	variation := PreparedVariation{ID: planned.ID, Format: "clone", Scenes: scenes, CloneVideo: &CloneVideoPlan{MaterialID: planned.VideoReferenceID, Mode: "preserve-copy", Analysis: "Áudio conferido", Transcript: &TakeCopy{Hook: "A", Body: "B", CTA: "C"}}}
	checked := variation
	checked.Copy = TakeCopy{Hook: "A", Body: "B", CTA: "C"}
	product := OrderProduct{}
	if err := validateProductPreserveCopy(&product, PreparedProduct{Variations: []PreparedVariation{checked}}); err != nil {
		t.Fatal(err)
	}
	checked.Copy.CTA = "D"
	if err := validateProductPreserveCopy(&product, PreparedProduct{Variations: []PreparedVariation{checked}}); err == nil {
		t.Fatal("transcript mismatch accepted")
	}
	if err := validateAgentClone(planned, variation); err != nil {
		t.Fatal(err)
	}
	variation.CloneVideo.MaterialID = uuid.NewString()
	if err := validateAgentClone(planned, variation); err == nil {
		t.Fatal("wrong MP4 accepted")
	}
	generator := Production{ID: uuid.NewString(), Name: "Teste", ReferenceID: uuid.NewString(), Scenes: scenes}
	generator.Scenes[2].ReuseImageFrom = "body"
	if _, err := generator.takes(materials.Material{}); err == nil {
		t.Fatal("reuse chain accepted")
	}
}

func TestAgentMultipleProductsAndProtectedClone(t *testing.T) {
	image := materials.Material{ID: uuid.NewString(), MIME: "image/png", Available: true}
	video := uuid.NewString()
	first := OrderProduct{ID: uuid.NewString(), Name: "Primeiro", ReferenceID: image.ID, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "novo", Count: 1}}}
	second := OrderProduct{ID: uuid.NewString(), Name: "Segundo", ReferenceID: image.ID, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "clone", VideoReferenceID: video, CloneMode: "preserve-copy", Count: 2}}}
	order := Summary{ID: uuid.NewString(), Name: "Vários", PreparationMode: AgentPreparation, ProductItems: []OrderProduct{first, second}, Materials: []materials.Material{image}}
	plan, err := PlanVariations(order)
	if err != nil {
		t.Fatal(err)
	}
	pub := OrderPublication{}
	for _, product := range order.ProductItems {
		prepared := PreparedProduct{ID: product.ID}
		for _, entry := range plan {
			if entry.ProductID != product.ID {
				continue
			}
			v := PreparedVariation{ID: entry.ID, Format: entry.Format, Scenes: []Scene{
				{ID: "hook", ImagePrompt: "foto", Copy: "A", VideoPrompt: "A"},
				{ID: "body", ReuseImageFrom: "hook", Copy: "B", VideoPrompt: "B"},
				{ID: "cta", ReuseImageFrom: "hook", Copy: "C", VideoPrompt: "C"},
			}}
			if entry.Format == "clone" {
				v.CloneVideo = &CloneVideoPlan{MaterialID: video, Mode: "preserve-copy", Analysis: "Conferido", Transcript: &TakeCopy{Hook: "A", Body: "B", CTA: "C"}}
			}
			prepared.Variations = append(prepared.Variations, v)
		}
		pub.Products = append(pub.Products, prepared)
	}
	commands, err := compileAgentPreparation(order, pub, uuid.NewString(), time.Now().UnixMilli())
	if err != nil || len(commands) != 1 || len(commands[0].Manifest.Tasks) != 9 {
		t.Fatal(commands, err)
	}
	pub.Products[1].Variations[1].Scenes[0].Copy = "D"
	pub.Products[1].Variations[1].Scenes[0].VideoPrompt = "D"
	pub.Products[1].Variations[1].CloneVideo.Transcript.Hook = "D"
	if _, err := compileAgentPreparation(order, pub, uuid.NewString(), time.Now().UnixMilli()); err == nil {
		t.Fatal("different transcripts for same video accepted")
	}
	pub.Products[1].Variations[1] = pub.Products[1].Variations[0]
	if _, err := compileAgentPreparation(order, pub, uuid.NewString(), time.Now().UnixMilli()); err == nil {
		t.Fatal("duplicate variation accepted")
	}
}
