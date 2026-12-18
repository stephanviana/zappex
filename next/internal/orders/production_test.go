package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

func TestProductionWithoutCreativeLibrary(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "app.sqlite")
	database, err := db.OpenReadWrite(ctx, databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	reference, err := materials.Import(ctx, database, t.TempDir(), bytes.NewReader(minimalPNGBytes()), "reference.png")
	if err != nil {
		t.Fatal(err)
	}
	input := Production{ID: uuid.NewString(), Name: "Direto", ReferenceID: reference.ID, Scenes: []Scene{
		{ID: "first", Name: "Abertura", ImagePrompt: "Fotografia exata", VideoPrompt: "Prompt livre sem template"},
		{ID: "last", Name: "Final", ReuseImageFrom: "first", VideoPrompt: "Anime a mesma imagem"},
	}}
	result, err := CreateProduction(ctx, database, input)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "prepared" || result.GenerationCounts.Images != 1 || result.GenerationCounts.Videos != 2 {
		t.Fatalf("%#v", result)
	}
	repeated, err := CreateProduction(ctx, database, input)
	if err != nil || repeated.ID != result.ID {
		t.Fatal(repeated, err)
	}
	input.Scenes[0].VideoPrompt = "Mudança"
	if _, err := CreateProduction(ctx, database, input); err == nil {
		t.Fatal("overwrite accepted")
	}
	_, clientID := setupAuthorizedExecutor(t, databasePath)
	clients := security.NewClientStore(database)
	approved, err := Approve(ctx, databasePath, nil, clients, result.ID, clientID, time.Now().UnixMilli())
	if err != nil || approved.State != "dispatched" {
		t.Fatal(approved, err)
	}
	commands, err := batches.NewDispatchStore(database).ListOpenForClient(ctx, clientID)
	if err != nil || len(commands) != 1 {
		t.Fatal(commands, err)
	}
	takes := commands[0].Command.Manifest.Tasks
	if takes[0].Original.VideoPrompt != "Prompt livre sem template" || takes[1].ReuseImageFrom != takes[0].ID {
		t.Fatal(takes)
	}
}

func TestPromptLimitsPreserveSpeech(t *testing.T) {
	if err := validatePrompt("Texto {{pendente}}"); err == nil {
		t.Fatal("placeholder accepted")
	}
	p := Production{ID: uuid.NewString(), Name: "Teste", ReferenceID: uuid.NewString(), Scenes: []Scene{{ID: "1", Name: "cena", VideoPrompt: "outro", Copy: "fala", ImagePrompt: "foto"}}}
	if _, err := p.takes(materials.Material{}); err == nil {
		t.Fatal("missing speech accepted")
	}
}
