package creativerules

import (
	"flashflow/internal/library"
	"os"
	"path/filepath"
	"testing"
)

func TestEffectiveCatalogAndPersonalEdits(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "package")
	local := filepath.Join(root, "personal")
	t.Setenv("FLASHFLOW_RULES_PACKAGE", pkg)
	write := func(folder string, files map[string]string) {
		t.Helper()
		if err := library.WriteDraft(folder, files); err != nil {
			t.Fatal(err)
		}
	}
	write(pkg, map[string]string{"base.md": "original", "formatos/alpha.md": "# Alpha", "formatos/beta.md": "# Beta"})
	store := Store(local)
	files, hash, err := store.Draft()
	if err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Fatal("reading created a directory")
	}
	if _, err := store.SaveFormat("alpha", "modified", hash, false); err == nil {
		t.Fatal("edited official format")
	}
	if _, err := store.SaveFormat("alpha", "modified", hash, true); err == nil {
		t.Fatal("duplicate ID")
	}
	if _, err := store.SaveFormat("../escape", "modified", hash, true); err == nil {
		t.Fatal("invalid ID")
	}
	status, err := store.SaveFormat("custom", "# Custom", hash, true)
	if err != nil || status.Sources["formatos/custom.md"] != "personal" {
		t.Fatal(status, err)
	}
	if _, err := os.Stat(filepath.Join(local, "base.md")); !os.IsNotExist(err) {
		t.Fatal("copied base")
	}
	write(pkg, map[string]string{"formatos/alpha.md": "# Updated"})
	if _, err := store.SaveFormat("custom", "outdated", status.DraftHash, false); err == nil {
		t.Fatal("ignored package change")
	}
	write(local, map[string]string{"base.md": "my base", "formatos/beta.md": "# My beta"})
	catalog, err := store.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.Entries()
	if err != nil || len(entries) != 3 || entries[0].Name != "Updated" || entries[0].Source != "official" || entries[1].Name != "My beta" || entries[1].Source != "personal" {
		t.Fatal(entries, err)
	}
	selected, err := store.SelectedMarkdown([]string{"alpha", "custom"})
	if err != nil || len(selected) != 3 || selected["base.md"] != "my base" || selected["formatos/custom.md"] != "# Custom" || selected["formatos/alpha.md"] != "# Updated" {
		t.Fatal(selected, err)
	}
	_, hash, err = store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.SaveMarkdown("formatos/alpha.md", "# Local", hash)
	if err != nil || saved.Sources["formatos/alpha.md"] != "personal" {
		t.Fatal(saved, err)
	}
	if raw, err := os.ReadFile(filepath.Join(pkg, "formatos", "alpha.md")); err != nil || string(raw) != "# Updated" {
		t.Fatal("package was modified")
	}
}

func TestConcurrentPersonalEditsPreserveFirstSave(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "package")
	t.Setenv("FLASHFLOW_RULES_PACKAGE", source)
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
	if err != nil || (files["formatos/local.md"] != "# A" && files["formatos/local.md"] != "# B") {
		t.Fatal(files, err)
	}
}
