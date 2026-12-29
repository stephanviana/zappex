package library

import (
	"strings"
	"testing"
)

func TestCatalogIsolatesInvalidFormatsAndPreservesRawFiles(t *testing.T) {
	catalog := Catalog{Files: map[string]string{
		"base.md": "Regras gerais", "formatos/good.md": "# Formato válido",
		"formatos/clone.md": "", "formatos/INVALID.md": "# Invalid",
	}, Sources: map[string]string{"formatos/good.md": "official"}}
	entries, err := catalog.Entries()
	if err != nil || len(entries) != 1 || entries[0].ID != "good" || entries[0].Source != "official" {
		t.Fatal(entries, err)
	}
	status, err := catalog.Status()
	if err != nil || !status.Configured || status.Problem == nil || !strings.Contains(*status.Problem, "clone.md") {
		t.Fatal(status, err)
	}
	if len(catalog.Files) != 4 {
		t.Fatal("invalid files were removed")
	}
	if _, err := selectDocuments(catalog.Files, []string{"clone"}); err == nil {
		t.Fatal("empty selected format accepted")
	}
	if _, err := selectDocuments(catalog.Files, []string{"good"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMarkdown(catalog.Files); err == nil {
		t.Fatal("invalid package accepted")
	}
}

func TestPersonalAuxiliaryDocumentsCannotReplaceVirtualOfficialBase(t *testing.T) {
	root := t.TempDir()
	if err := WriteDraft(root, map[string]string{"base.md": "Personal base", "instrucoes/base-oficial.md": "Personal auxiliary document", "formatos/demo.md": "# Demo"}); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root, Namespaced: true, Defaults: func() (map[string]string, error) {
		return map[string]string{"base.md": "Official base", "formatos/demo.md": "# Official"}, nil
	}}
	catalog, err := store.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	if catalog.Files[OfficialBase] != "Official base" || catalog.Files["instrucoes/personal/base-oficial.md"] != "Personal auxiliary document" {
		t.Fatal(catalog.Files)
	}
	hash, err := FilesHash(catalog.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveMarkdown(OfficialBase, "changed", hash); err == nil {
		t.Fatal("virtual official base was editable")
	}
	if _, err := store.SaveMarkdown("instrucoes/personal/base-oficial.md", "Personal edit", hash); err != nil {
		t.Fatal(err)
	}
	actual, err := ReadText(root+"/instrucoes/base-oficial.md", MaxModularFileSize)
	if err != nil || actual != "Personal edit" {
		t.Fatal(actual, err)
	}
}
