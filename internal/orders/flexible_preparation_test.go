package orders

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"flashflow/internal/db"
	"flashflow/internal/library"
	"flashflow/internal/materials"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

func TestFlexibleCapturedOrderSilentScenes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "app.sqlite")
	img, _ := seedMaterials(t, path, filepath.Join(root, "materials"))
	files := map[string]string{"base.md": "Siga o formato.", "formatos/livre.md": "# Livre\nUma cena sem fala."}
	rules := filepath.Join(root, "rules")
	if err := library.WriteDraft(rules, files); err != nil {
		t.Fatal(err)
	}
	cat, err := library.MarkdownCatalogue(files)
	if err != nil {
		t.Fatal(err)
	}
	product := OrderProduct{ID: uuid.NewString(), Name: "Produto", ReferenceID: img.ID, Materials: []string{img.ID}, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "livre", Count: 1}}}
	draft := OrderDraft{ID: uuid.NewString(), Name: "Uma cena", Products: []OrderProduct{product}}
	order, err := Create(t.Context(), path, draft, cat)
	if err != nil || order.PreparationMode != FlexiblePreparation {
		t.Fatal(order, err)
	}
	now := time.Now().UnixMilli()
	store := &library.Store{Root: rules}
	lease, err := Claim(t.Context(), path, store, order.ID, "test", false, now)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := Context(t.Context(), path, store, order.ID, lease.LeaseID, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.WriteDraft(rules, map[string]string{"formatos/livre.md": "# Livre\nAgora três cenas com fala."}); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanVariations(order)
	v := PreparedVariation{ID: plan[0].ID, Format: "livre", Scenes: []Scene{{ID: "produto", Name: "Produto", ImagePrompt: "Fotografia do produto", VideoPrompt: "Movimento suave. Sem diálogos ou narração."}}}
	pub := OrderPublication{LeaseID: lease.LeaseID, LibraryRevision: ctx.Revision, Products: []PreparedProduct{{ID: product.ID, Variations: []PreparedVariation{v}}}}
	database, err := db.OpenReadWrite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	result, err := Publish(t.Context(), path, store, security.NewClientStore(database), order.ID, pub, now)
	if err != nil || result.GenerationCounts.Videos != 1 || result.GenerationCounts.Images != 1 {
		t.Fatal(result, err)
	}
	_, client := setupAuthorizedExecutor(t, path)
	approved, err := Approve(t.Context(), path, nil, security.NewClientStore(database), order.ID, client, now)
	if err != nil || approved.GenerationCounts.Videos != 1 {
		t.Fatal(approved, err)
	}
	snap, err := CapturedRevision(t.Context(), path, nil, ctx.Revision)
	if err != nil || snap.Files["formatos/livre.md"] != files["formatos/livre.md"] {
		t.Fatal(snap, err)
	}
}

func TestFlexibleBatchKeepsVariationsTogether(t *testing.T) {
	for _, counts := range [][]int{{1}, {1, 2, 5}, {10, 10}, {18, 1}} {
		t.Run(fmt.Sprint(counts), func(t *testing.T) {
			image, _ := seedMaterials(t, filepath.Join(t.TempDir(), "m.sqlite"), t.TempDir())
			product := OrderProduct{ID: uuid.NewString(), Name: "Produto", ReferenceID: image.ID, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "livre", Count: len(counts)}}}
			order := Summary{ID: uuid.NewString(), Name: "Livre", PreparationMode: FlexiblePreparation, ProductItems: []OrderProduct{product}, Materials: []materials.Material{image}}
			plan, _ := PlanVariations(order)
			pub := OrderPublication{Products: []PreparedProduct{{ID: product.ID}}}
			total := 0
			for j, n := range counts {
				total += n
				v := PreparedVariation{ID: plan[j].ID, Format: "livre"}
				for k := 0; k < n; k++ {
					scene := Scene{ID: fmt.Sprintf("c%d", k), Name: "Cena", VideoPrompt: "Sem fala"}
					if k == 0 {
						scene.ImagePrompt = "Foto"
					} else {
						scene.ReuseImageFrom = "c0"
					}
					v.Scenes = append(v.Scenes, scene)
				}
				pub.Products[0].Variations = append(pub.Products[0].Variations, v)
			}
			commands, err := compileAgentPreparation(order, pub, uuid.NewString(), time.Now().UnixMilli())
			if err != nil {
				t.Fatal(err)
			}
			got := 0
			for _, cmd := range commands {
				if len(cmd.Manifest.Tasks) > 18 {
					t.Fatal("project exceeded take limit")
				}
				ids := map[string]bool{}
				for _, task := range cmd.Manifest.Tasks {
					got++
					if task.ReuseImageFrom != "" && !ids[task.ReuseImageFrom] {
						t.Fatal("shared image crossed project", task)
					}
					if task.Original.Copy != "" {
						t.Fatal("invented speech")
					}
					ids[task.ID] = true
				}
			}
			if got != total {
				t.Fatal(got, total)
			}
			order.PreparationMode = AgentPreparation
			if _, err := compileAgentPreparation(order, pub, uuid.NewString(), time.Now().UnixMilli()); err == nil {
				t.Fatal("legacy contract relaxed")
			}
		})
	}
}

func TestFlexibleTranscriptProtectsSilentAndSpokenScenes(t *testing.T) {
	video := uuid.NewString()
	v := PreparedVariation{Scenes: []Scene{{ID: "produto"}, {ID: "uso", Copy: "Confira"}}}
	v.CloneVideo = &CloneVideoPlan{Mode: "preserve-copy", MaterialID: video, Analysis: "Conferido", SceneTranscript: []SceneTranscript{{ID: "produto"}, {ID: "uso", Copy: "Confira"}}}
	product := PreparedProduct{Variations: []PreparedVariation{v, v}}
	check := func(want bool) {
		t.Helper()
		err := validatePreservedSpeech(FlexiblePreparation, &OrderProduct{}, product)
		if (err == nil) != want {
			t.Fatal(want, err)
		}
	}
	check(true)
	product.Variations[1].Scenes = append([]Scene(nil), v.Scenes...)
	product.Variations[1].Scenes[0].Copy = "Inventado"
	check(false)
	product.Variations[1].Scenes[0].Copy = ""
	product.Variations[1].CloneVideo = &CloneVideoPlan{Mode: "preserve-copy", MaterialID: video, Analysis: "Conferido"}
	check(false)
}

func TestFlexibleRejectsInvalidScenes(t *testing.T) {
	image := materials.Material{ID: uuid.NewString(), MIME: "image/png", Available: true}
	product := OrderProduct{ID: uuid.NewString(), Name: "Produto", ReferenceID: image.ID, Groups: []OrderGroup{{ID: uuid.NewString(), Format: "livre", Count: 1}}}
	order := Summary{ID: uuid.NewString(), Name: "Livre", PreparationMode: FlexiblePreparation, ProductItems: []OrderProduct{product}, Materials: []materials.Material{image}}
	plan, _ := PlanVariations(order)
	scene := Scene{ID: "produto", Name: "Produto", ImagePrompt: "Foto", VideoPrompt: "Sem fala"}
	cases := [][]Scene{nil, make([]Scene, 19), {scene, scene}, {{ID: "p", Name: "P", ImagePrompt: "Foto", Copy: "Fala ausente", VideoPrompt: "Sem fala"}}, {{ID: "p", Name: "P", ImagePrompt: "Foto", VideoPrompt: "{{pendente}}"}}, {scene, {ID: "s", Name: "S", ReuseImageFrom: "inexistente", VideoPrompt: "Sem fala"}}}
	for i, scenes := range cases {
		pub := OrderPublication{Products: []PreparedProduct{{ID: product.ID, Variations: []PreparedVariation{{ID: plan[0].ID, Format: "livre", Scenes: scenes}}}}}
		if _, err := compileAgentPreparation(order, pub, uuid.NewString(), 1); err == nil {
			t.Fatal("invalid scenes accepted", i)
		}
	}
}
