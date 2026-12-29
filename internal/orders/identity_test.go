package orders

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"zappex/internal/materials"
)

func TestIdentityRenamePreservesFrozenCommands(t *testing.T) {
	material := materials.Material{ID: uuid.NewString(), MIME: "image/png", SHA256: strings.Repeat("a", 64), Size: 10, Available: true}
	production := Production{ID: uuid.NewString(), Name: "Preservado", ReferenceID: material.ID, Scenes: []Scene{
		{ID: "first", Name: "Cena", ImagePrompt: "Imagem original", VideoPrompt: "Vídeo original"},
	}}
	if err := production.normalize(); err != nil {
		t.Fatal(err)
	}
	takes, err := production.takes(material)
	if err != nil {
		t.Fatal(err)
	}
	order := Summary{ID: production.ID, Name: production.Name}
	commands, err := chunkTakesIntoCommands(order, "", 0, takes, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan := freeze(OrderPublication{}, commands)
	if plan.Contract != "zappex/1" {
		t.Fatalf("new plan has old contract: %s", plan.Contract)
	}
	expected, err := MarshalCompactJSON(commands[0].Manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"zappex/1", "flashflow/1", "unknown/1"} {
		t.Run(contract, func(t *testing.T) {
			plan.Contract = contract
			raw, err := MarshalCompactJSON(plan)
			if err != nil {
				t.Fatal(err)
			}
			hash, err := ContentHash(plan)
			if err != nil {
				t.Fatal(err)
			}
			order.PreparationHash = &hash
			approved, err := approvedCommands(order, raw, nil, uuid.NewString(), 1000)
			if contract == "unknown/1" {
				if err == nil {
					t.Fatal("unknown contract accepted")
				}
				return
			}
			if err != nil || len(approved) != 1 {
				t.Fatalf("historical plan rejected: %v", err)
			}
			current, err := MarshalCompactJSON(approved[0].Manifest)
			if err != nil || current != expected {
				t.Fatalf("manifest changed during identity rename: %s (%v)", current, err)
			}
		})
	}
}
