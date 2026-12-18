package orders

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"github.com/google/uuid"
)

func testCatalogue() []library.CatalogueEntry {
	return []library.CatalogueEntry{
		{
			Version:      1,
			ID:           "factory",
			Name:         "Fábrica Padrão",
			Format:       "factory",
			Label:        "Fábrica Padrão",
			Path:         "formatos/factory.md",
			MetadataPath: "formatos/factory.json",
			ImageSources: library.TakeImageSources{Hook: "hook", Body: "body", CTA: "body"},
			Images:       2,
			Videos:       3,
		},
		{
			Version:      1,
			ID:           "clone",
			Name:         "Clonar formato de vídeo",
			Format:       "clone",
			Label:        "Clonar formato de vídeo",
			Path:         "formatos/clone.md",
			MetadataPath: "formatos/clone.json",
			ImageSources: library.TakeImageSources{Hook: "hook", Body: "body", CTA: "body"},
			Images:       3,
			Videos:       3,
			ScenePlan:    &library.ScenePlanBounds{MinImages: 1, MaxImages: 3},
		},
	}
}

func seedMaterials(t *testing.T, dbPath, matDir string) (materials.Material, materials.Material) {
	t.Helper()
	database, err := db.OpenReadWrite(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	pngBytes := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	mp4Bytes := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1', 'm', 'd', 'a', 't'}

	img, err := materials.Import(context.Background(), database, matDir, bytes.NewReader(pngBytes), "produto.png")
	if err != nil {
		t.Fatal(err)
	}
	vid, err := materials.Import(context.Background(), database, matDir, bytes.NewReader(mp4Bytes), "ref.mp4")
	if err != nil {
		t.Fatal(err)
	}
	return img, vid
}

func TestCreateIdempotentGetCancelAndClearCycleRestart(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.sqlite")
	matDir := filepath.Join(root, "materials")
	img, vid := seedMaterials(t, dbPath, matDir)
	cat := testCatalogue()

	draft := OrderDraft{
		ID:         uuid.NewString(),
		Name:       "Campanha Novembro",
		ImageModel: DefaultImageModel,
		VideoModel: DefaultOrderVideoModel,
		Products: []OrderProduct{
			{
				ID:          uuid.NewString(),
				Name:        "Kit Garrafa",
				Information: "Aço inox 500ml",
				Materials:   []string{img.ID, vid.ID},
				ReferenceID: img.ID,
				Groups: []OrderGroup{
					{
						ID:     uuid.NewString(),
						Format: "factory",
						Count:  2,
					},
					{
						ID:               uuid.NewString(),
						Format:           "clone",
						Count:            1,
						VideoReferenceID: vid.ID,
						CloneMode:        "preserve-copy",
					},
				},
			},
		},
	}

	created, err := Create(context.Background(), dbPath, draft, cat)
	if err != nil {
		t.Fatal(err)
	}
	if created.Number != 1 || created.Cycle != 0 || !created.Clearable || len(created.Materials) != 2 {
		t.Fatalf("unexpected created order: %#v", created)
	}
	if created.ProductItems[0].Groups[0].ImageSources == nil || created.ProductItems[0].Groups[0].ImageSources.CTA != "body" {
		t.Fatalf("expected imageSources populated from format metadata: %#v", created.ProductItems[0].Groups[0])
	}

	// Idempotent repeat succeeds; modified draft with same ID fails.
	repeated, err := Create(context.Background(), dbPath, draft, cat)
	if err != nil || repeated.ID != created.ID {
		t.Fatalf("expected idempotent repeat, got %#v (%v)", repeated, err)
	}
	modified := draft
	modified.Name = "Outro Nome"
	if _, err := Create(context.Background(), dbPath, modified, cat); err == nil {
		t.Fatal("expected conflicting body_hash for existing ID to fail")
	}

	byNumber, err := Get(context.Background(), dbPath, "1")
	if err != nil || byNumber.ID != created.ID {
		t.Fatalf("expected lookup by public number 1, got %#v (%v)", byNumber, err)
	}

	cancelled, err := Cancel(context.Background(), dbPath, created.ID)
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("expected cancelled state, got %#v (%v)", cancelled, err)
	}

	cleared, err := Clear(context.Background(), dbPath, []string{created.ID})
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Cleared != 1 || cleared.NextNumber != 1 {
		t.Fatalf("expected empty cycle restart at #1, got %#v", cleared)
	}

	// Next order starts in cycle 1 as #1.
	draft2 := draft
	draft2.ID = uuid.NewString()
	nextOrder, err := Create(context.Background(), dbPath, draft2, cat)
	if err != nil {
		t.Fatal(err)
	}
	if nextOrder.Cycle != 1 || nextOrder.Number != 1 {
		t.Fatalf("expected cycle 1 number 1, got cycle=%d number=%d", nextOrder.Cycle, nextOrder.Number)
	}
}

func TestValidationRejectsInvalidMaterialsAndFormatRules(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.sqlite")
	matDir := filepath.Join(root, "materials")
	img, vid := seedMaterials(t, dbPath, matDir)
	cat := testCatalogue()

	// Video cannot be primary reference.
	badRef := OrderDraft{
		ID:   uuid.NewString(),
		Name: "Ref inválida",
		Products: []OrderProduct{
			{
				ID:          uuid.NewString(),
				Name:        "Produto",
				Materials:   []string{vid.ID},
				ReferenceID: vid.ID,
				Groups:      []OrderGroup{{ID: uuid.NewString(), Format: "factory", Count: 1}},
			},
		},
	}
	if _, err := Create(context.Background(), dbPath, badRef, cat); err == nil {
		t.Fatal("expected MP4 as referenceId to fail")
	}

	// Clone requires MP4 reference.
	missingVideo := OrderDraft{
		ID:   uuid.NewString(),
		Name: "Sem vídeo",
		Products: []OrderProduct{
			{
				ID:          uuid.NewString(),
				Name:        "Produto",
				Materials:   []string{img.ID},
				ReferenceID: img.ID,
				Groups:      []OrderGroup{{ID: uuid.NewString(), Format: "clone", Count: 1}},
			},
		},
	}
	if _, err := Create(context.Background(), dbPath, missingVideo, cat); err == nil {
		t.Fatal("expected clone without MP4 to fail")
	}
}
