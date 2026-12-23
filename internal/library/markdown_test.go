package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarkdownCatalogueAndEditingWithoutMetadata(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{"base.md": "Texto livre sem marcadores.", "formatos/inedito.md": "# Formato Inédito\nDireção criativa.", "formatos/sem-titulo.md": "Texto sem título"}
	if err := WriteDraft(root, files); err != nil {
		t.Fatal(err)
	}
	catalogue, err := MarkdownCatalogue(files)
	if err != nil || len(catalogue) != 2 || catalogue[0].Name != "Formato Inédito" || catalogue[1].Name != "sem-titulo" {
		t.Fatal(catalogue, err)
	}
	selected, err := SelectedMarkdown(root, []string{"inedito"})
	if err != nil || len(selected) != 2 {
		t.Fatal(selected, err)
	}
	status, err := MarkdownStatus(root)
	if err != nil || !status.Configured {
		t.Fatal(status, err)
	}
	changed, err := SaveMarkdown(root, "formatos/inedito.md", "# Novo título", status.DraftHash)
	if err != nil || changed.DraftHash == status.DraftHash {
		t.Fatal(changed, err)
	}
	if _, err := SaveMarkdown(root, "base.md", "Texto", status.DraftHash); err == nil {
		t.Fatal("stale edit accepted")
	}
	if _, err := SelectedMarkdown(root, []string{"ausente"}); err == nil {
		t.Fatal("missing format accepted")
	}
	if _, err := SaveMarkdown(root, "../escape.md", "Texto", changed.DraftHash); err == nil {
		t.Fatal("path escaped")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
	if _, err := os.Stat(filepath.Join(root, MetadataFile)); !os.IsNotExist(err) {
		t.Fatal("metadata created", err)
	}
}
