package desktop

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/orders"
	"github.com/google/uuid"
)

func TestServiceUsesDesktopRootAndDatabaseOverride(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FLASHFLOW_HOME", root)
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("MATERIALS_DIR", "")
	t.Setenv("FLASHFLOW_LIBRARY_DIR", "")
	t.Setenv("LIBRARY_DIR", "")
	service, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if service.DatabasePath() != filepath.Join(root, "data", "flashflow.sqlite") {
		t.Fatal("desktop storage changed")
	}
	if _, err := service.ListFormats(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "biblioteca")); !os.IsNotExist(err) {
		t.Fatal("startup created an optional library")
	}
	explicit := filepath.Join(root, "custom.sqlite")
	t.Setenv("DATABASE_PATH", explicit)
	service, err = New()
	if err != nil || service.DatabasePath() != explicit {
		t.Fatal("database override ignored")
	}
	snapshot, err := service.ListOrders()
	if err != nil || snapshot.DatabaseExists {
		t.Fatal("missing database was created")
	}
}

func TestServiceEndToEndLibraryCreateAndClearOrder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FLASHFLOW_HOME", root)
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("MATERIALS_DIR", "")
	t.Setenv("FLASHFLOW_LIBRARY_DIR", "")
	t.Setenv("LIBRARY_DIR", "")

	libDir := filepath.Join(root, "biblioteca")
	_ = os.MkdirAll(filepath.Join(libDir, "formatos"), 0o700)
	tpl := "Cinematography: Shot {{duracao_segundos}}s.\nDialogue: \"{{fala}}\"\nVisual exclusions: pure footage."
	base := "<!-- flow-base:1 -->\n\n# [common] Regras\n\nBase.\n\n# [copy] Copy\n\nCopy.\n\n# [image] Imagem\n\nImg.\n\n# [animation] Anim\n\n## Fábrica — g\n\n```text\n" + tpl + "\n```\n\n## Vendedora — v\n\n```text\n" + tpl + "\n```\n"
	_ = os.WriteFile(filepath.Join(libDir, "base.md"), []byte(base), 0o600)
	_ = os.WriteFile(filepath.Join(libDir, "formatos", "factory.md"), []byte("# Fábrica"), 0o600)
	_ = os.WriteFile(filepath.Join(libDir, "formatos", "factory.json"), []byte(`{"version":1,"id":"factory","name":"Fábrica Padrão","images":{"hook":"hook","body":"body","cta":"body"},"templates":{"hook":{"file":"base.md","heading":"Fábrica"},"body":{"file":"base.md","heading":"Vendedora"},"cta":{"file":"base.md","heading":"Vendedora"}}}`), 0o600)

	svc, err := New()
	if err != nil {
		t.Fatal(err)
	}
	formats, err := svc.ListFormats()
	if err != nil || len(formats.Formats) != 1 || !formats.Status.Configured {
		t.Fatalf("unexpected formats snapshot: %#v (%v)", formats, err)
	}

	database, err := db.OpenReadWrite(context.Background(), svc.DatabasePath())
	if err != nil {
		t.Fatal(err)
	}
	pngBytes := []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	mat, err := materials.Import(context.Background(), database, svc.MaterialsDir(), bytes.NewReader(pngBytes), "ref.png")
	database.Close()
	if err != nil {
		t.Fatal(err)
	}

	created, err := svc.CreateOrder(orders.OrderDraft{
		ID:         uuid.NewString(),
		Name:       "Pedido Wails",
		ImageModel: orders.DefaultImageModel,
		VideoModel: orders.DefaultOrderVideoModel,
		Products: []orders.OrderProduct{
			{
				ID:          uuid.NewString(),
				Name:        "Produto Teste",
				Information: "Detalhes",
				Materials:   []string{mat.ID},
				ReferenceID: mat.ID,
				Groups: []orders.OrderGroup{
					{ID: uuid.NewString(), Format: "factory", Count: 2},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Number != 1 || created.Products != 1 {
		t.Fatalf("unexpected created order: %#v", created)
	}

	cleared, err := svc.ClearOrders([]string{created.ID})
	if err != nil || cleared.Cleared != 1 || cleared.NextNumber != 1 {
		t.Fatalf("unexpected clear result: %#v (%v)", cleared, err)
	}
}
