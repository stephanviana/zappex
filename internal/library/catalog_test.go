package library

import (
	"testing"
)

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
