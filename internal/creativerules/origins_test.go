package creativerules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersonalCopyKeepsOriginalPackageProvenance(t *testing.T) {
	root := t.TempDir()
	personal, database := filepath.Join(root, "personal"), filepath.Join(root, "data.sqlite")
	t.Setenv("ZAPPEX_RULES_PACKAGE", filepath.Join(root, "missing"))
	install := func(version, title string) PackageInfo {
		t.Helper()
		raw := packageZip(t, version, map[string]string{"base.md": "Base", "formatos/demo.md": title})
		info, err := PreviewPackage(raw)
		if err != nil {
			t.Fatal(err)
		}
		installed, err := InstallPackage(root, personal, database, raw, info.Hash)
		if err != nil {
			t.Fatal(err)
		}
		return installed
	}
	first := install("2.0.0", "# Original")
	store := Store(personal, database)
	_, hash, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	if err := CreatePersonalCopy(personal, database, "personal/mine", "# My copy", hash, "official/demo"); err != nil {
		t.Fatal(err)
	}
	origins, err := FormatOrigins(personal, database)
	before := origins["personal/mine"]
	if err != nil || len(origins) != 1 || before.SourceID != "official/demo" || before.PackageVersion != "2.0.0" || before.PackageHash != first.Hash || before.CreatedAt == 0 {
		t.Fatal(origins, err)
	}
	install("2.1.0", "# Updated official")
	_, hash, err = store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	status, err := store.SaveFormat("mine", "# Edited personal copy", hash, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.SaveFormat("custom", "# Independent", status.DraftHash, true); err != nil {
		t.Fatal(err)
	}
	after, err := FormatOrigins(personal, database)
	if err != nil || len(after) != 1 || after["personal/mine"] != before {
		t.Fatal("provenance changed after updating package or editing copy", after, err)
	}
	other, err := FormatOrigins(filepath.Join(root, "other-library"), database)
	if err != nil || len(other) != 0 {
		t.Fatal("provenance crossed library boundary", other, err)
	}
	files, err := os.ReadDir(personal)
	if err != nil || len(files) != 1 || files[0].Name() != "formatos" {
		t.Fatal("metadata leaked into editable folder", files, err)
	}
}

func TestOriginReadsDoNotInitializeStorage(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	origins, err := FormatOrigins(filepath.Join(root, "personal"), filepath.Join(root, "data.sqlite"))
	if err != nil || len(origins) != 0 {
		t.Fatal(origins, err)
	}
	if _, err = os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("reading initialized storage", err)
	}
}

func TestPersonalCopyRejectsUnavailableSourceAndStaleContext(t *testing.T) {
	root := t.TempDir()
	personal, database := filepath.Join(root, "personal"), filepath.Join(root, "data.sqlite")
	raw := packageZip(t, "2.0.0", map[string]string{"base.md": "Base", "formatos/demo.md": "# Demo"})
	info, err := PreviewPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = InstallPackage(root, personal, database, raw, info.Hash); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"personal/demo", "official/missing", "official/demo"} {
		if err = CreatePersonalCopy(personal, database, "mine", "# Mine", "stale", source); err == nil {
			t.Fatal("invalid copy accepted", source)
		}
	}
	if _, err = os.Stat(personal); !os.IsNotExist(err) {
		t.Fatal("rejected copy initialized personal library", err)
	}
	origins, err := FormatOrigins(personal, database)
	if err != nil || len(origins) != 0 {
		t.Fatal("rejected copy recorded provenance", origins, err)
	}
}
