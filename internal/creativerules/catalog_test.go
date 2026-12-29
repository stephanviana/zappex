package creativerules

import (
	"os"
	"path/filepath"
	"testing"
	"zappex/internal/library"
)

func TestEffectiveCatalogAndPersonalEdits(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "package")
	local := filepath.Join(root, "personal")
	t.Setenv("ZAPPEX_RULES_PACKAGE", pkg)
	write := func(folder string, files map[string]string) {
		t.Helper()
		if err := library.WriteDraft(folder, files); err != nil {
			t.Fatal(err)
		}
	}
	write(pkg, map[string]string{"base.md": "original", "formatos/alpha.md": "# Alpha", "formatos/beta.md": "# Beta"})
	store := Store(local, filepath.Join(root, "data.sqlite"))
	_, hash, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Fatal("reading created personal directory")
	}
	if _, err := store.SaveFormat("official/alpha", "modified", hash, false); err == nil {
		t.Fatal("edited official")
	}
	status, err := store.SaveFormat("alpha", "# My alpha", hash, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveFormat("alpha", "duplicate", status.DraftHash, true); err == nil {
		t.Fatal("duplicate personal ID")
	}
	catalog, err := store.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.Entries()
	if err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	byID := map[string]library.CatalogueEntry{}
	for _, entry := range entries {
		byID[entry.ID] = entry
	}
	if byID["official/alpha"].Name != "Alpha" || byID["personal/alpha"].Name != "My alpha" {
		t.Fatal(entries)
	}
	selected, err := store.SelectedMarkdown([]string{"official/alpha", "personal/alpha"})
	if err != nil || selected["formatos/official/alpha.md"] != "# Alpha" || selected["formatos/personal/alpha.md"] != "# My alpha" {
		t.Fatal(selected, err)
	}
	legacy, err := store.SelectedMarkdown([]string{"alpha"})
	if err != nil || legacy["formatos/alpha.md"] != "# My alpha" {
		t.Fatal(legacy, err)
	}
	write(pkg, map[string]string{"formatos/alpha.md": "# Updated"})
	if _, err := store.SaveFormat("personal/alpha", "stale", status.DraftHash, false); err == nil {
		t.Fatal("package update ignored")
	}
	if raw, err := os.ReadFile(filepath.Join(local, "formatos", "alpha.md")); err != nil || string(raw) != "# My alpha" {
		t.Fatal("personal copy changed", err)
	}
	if raw, err := os.ReadFile(filepath.Join(pkg, "formatos", "alpha.md")); err != nil || string(raw) != "# Updated" {
		t.Fatal("official copy changed", err)
	}
}

func TestConcurrentPersonalEditsPreserveFirstSave(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "package")
	t.Setenv("ZAPPEX_RULES_PACKAGE", source)
	if err := library.WriteDraft(source, map[string]string{"base.md": "base", "formatos/sample.md": "# Sample"}); err != nil {
		t.Fatal(err)
	}
	store := Store(filepath.Join(root, "personal"))
	_, hash, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.SaveFormat("local", "# Draft", hash, true)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, title := range []string{"# A", "# B"} {
		go func() { _, err := store.SaveFormat("local", title, status.DraftHash, false); results <- err }()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatal("expected exactly one save", first, second)
	}
	files, _, err := store.Draft()
	if err != nil || (files["formatos/personal/local.md"] != "# A" && files["formatos/personal/local.md"] != "# B") {
		t.Fatal(files, err)
	}
}
