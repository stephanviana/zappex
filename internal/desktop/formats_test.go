package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"zappex/internal/library"
	"zappex/internal/paths"
)

func TestGeneralRulesReadUsesEffectiveCatalogWithoutCreatingPersonalDirectory(t *testing.T) {
	root := t.TempDir()
	official, personal := filepath.Join(root, "official"), filepath.Join(root, "personal")
	t.Setenv("ZAPPEX_RULES_PACKAGE", official)
	if err := library.WriteDraft(official, map[string]string{"base.md": "Regras oficiais", "formatos/demo.md": "# Demo"}); err != nil {
		t.Fatal(err)
	}
	service := &Service{paths: paths.DesktopPaths{LibraryDir: personal}}
	first, err := service.ReadCreativeRules()
	if err != nil || first.Text != "Regras oficiais" || first.Hash == "" {
		t.Fatal(first, err)
	}
	if _, err := os.Stat(personal); !os.IsNotExist(err) {
		t.Fatal("read created a personal directory", err)
	}
	if err := library.WriteDraft(personal, map[string]string{"base.md": "Regras pessoais"}); err != nil {
		t.Fatal(err)
	}
	effective, err := service.ReadCreativeRules()
	if err != nil || effective.Text != "Regras pessoais" || effective.Hash == first.Hash {
		t.Fatal(effective, err)
	}
}
