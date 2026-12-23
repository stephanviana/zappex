package orders

import (
	"flashflow/internal/batches"
	"flashflow/internal/materials"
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

func TestHistoricalPreparationCannotBeRecompiled(t *testing.T) {
	raw, err := MarshalCompactJSON(map[string]any{"products": []PreparedProduct{}, "libraryRevision": strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := ContentHash(map[string]any{"products": []PreparedProduct{}, "libraryRevision": strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	order := Summary{ID: uuid.NewString(), PreparationHash: &hash}
	if _, err := approvedCommands(order, raw, nil, uuid.NewString(), 1000); err == nil {
		t.Fatal("historical preparation without manifest was recompiled")
	}
	if _, err := compileAgentPreparation(order, OrderPublication{}, uuid.NewString(), 1000); err == nil {
		t.Fatal("historical order accepted a scene publication")
	}
}
