package orders

import (
	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/materials"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestHistoricalManifestRemainsUnchangedWithoutLibrary(t *testing.T) {
	material := materials.Material{ID: uuid.NewString(), MIME: "image/png", SHA256: strings.Repeat("a", 64), Size: 10, Available: true}
	manifest := batches.ImportManifest{Version: 1, ID: uuid.NewString(), Tasks: []batches.ImportTake{
		{ID: uuid.NewString(), Product: "Histórico", Video: "clone · anterior", Take: "01-Gancho", Reference: MaterialFilename(material),
			Original: batches.OriginalPrompts{ImagePrompt: "Imagem histórica", VideoPrompt: "Prompt histórico integral", Copy: "Fala"}, Output: &batches.TakeOutput{GroupID: uuid.NewString(), Filename: "destino-original.mp4"}},
	}}
	raw, err := MarshalCompactJSON(map[string]any{"products": []PreparedProduct{}, "manifests": []batches.ImportManifest{manifest}})
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := ContentHash(map[string]any{"products": []PreparedProduct{}, "manifests": []batches.ImportManifest{manifest}})
	order := Summary{ID: uuid.NewString(), Name: "Histórico", PreparationHash: &hash, Materials: []materials.Material{material}}
	commands, err := approvedCommands(order, raw, nil, uuid.NewString(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	old, _ := MarshalCompactJSON(manifest)
	current, _ := MarshalCompactJSON(commands[0].Manifest)
	if old != current {
		t.Fatal("historical manifest changed")
	}
	order.Materials[0].Available = false
	if _, err := approvedCommands(order, raw, nil, uuid.NewString(), 1000); err == nil {
		t.Fatal("unavailable historical material accepted")
	}
}
func TestLegacyCloneImageStrategies(t *testing.T) {
	for _, strategy := range []string{"", "hook-body", "shared"} {
		t.Run(strategy, func(t *testing.T) {
			v := PreparedVariation{Format: "clone", HookImage: &CreativeImage{Prompt: "hook"}, PresenterImage: &CreativeImage{Prompt: "body"}, Copy: TakeCopy{Hook: "h", Body: "b", CTA: "c"},
				CloneVideo: &CloneVideoPlan{Analysis: "análise", ImageStrategy: strategy}}
			if strategy == "shared" {
				v.PresenterImage = nil
			}
			ids := [3]string{"h", "b", "c"}
			stages, err := legacyCloneStages(VariationPlanItem{}, v, ids)
			if err != nil {
				t.Fatal(err)
			}
			if strategy == "shared" {
				if stages[1].reuseFrom != "h" || stages[2].reuseFrom != "h" {
					t.Fatal(stages)
				}
			} else if stages[1].reuseFrom != "" || stages[2].reuseFrom != "b" {
				t.Fatal(stages)
			}
		})
	}
}
