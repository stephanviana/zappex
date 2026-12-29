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

func TestWorkspacePathResolutionDoesNotInitializeDirectory(t *testing.T) {
	target := filepath.Join(t.TempDir(), "agent", "workspace")
	t.Setenv("ZAPPEX_AGENT_WORKSPACE", target)
	if resolved := agentWorkspace(); resolved != target {
		t.Fatal(resolved)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("path resolution created a directory", err)
	}
}

func TestCopyAllRulesKeepsOriginsAndGeneralRulesMode(t *testing.T) {
	root := t.TempDir()
	official := filepath.Join(root, "official")
	personal := filepath.Join(root, "personal")
	t.Setenv("ZAPPEX_RULES_PACKAGE", official)
	if err := library.WriteDraft(official, map[string]string{"base.md": "Official", "formatos/demo.md": "# Demo"}); err != nil {
		t.Fatal(err)
	}
	service := &Service{paths: paths.DesktopPaths{LibraryDir: personal, DatabasePath: filepath.Join(root, "data.sqlite")}}
	status, err := service.SeedCreativeRules()
	if err != nil || status.BaseMode != "official" {
		t.Fatal(status, err)
	}
	formats, err := service.ListFormats()
	if err != nil || len(formats.Formats) != 2 {
		t.Fatal(formats, err)
	}
	ids := map[string]bool{}
	for _, entry := range formats.Formats {
		ids[entry.ID] = true
	}
	if !ids["official/demo"] || !ids["personal/demo"] {
		t.Fatal(ids)
	}
	origin := formats.Origins["personal/demo"]
	if origin.SourceID != "official/demo" || origin.PackageVersion == "" || origin.PackageHash == "" || origin.CreatedAt == 0 {
		t.Fatal("copy lost package provenance", origin)
	}
	if err := os.WriteFile(filepath.Join(personal, "formatos", "demo.md"), []byte("# My edited copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SeedCreativeRules(); err == nil {
		t.Fatal("reseed accepted over personal content")
	}
	if raw, err := os.ReadFile(filepath.Join(personal, "formatos", "demo.md")); err != nil || string(raw) != "# My edited copy" {
		t.Fatal("personal copy changed", err)
	}
}
