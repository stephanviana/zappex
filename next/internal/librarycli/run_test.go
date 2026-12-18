package librarycli

import (
	"os"
	"path/filepath"
	"testing"

	seed "flow-batch-automator/desktop/creative-rules"
	"flow-batch-automator/desktop/internal/library"
)

func TestIndependentPackageInstallAndRestore(t *testing.T) {
	source, _ := filepath.Abs("../../../creative-rules")
	t.Setenv("FLASHFLOW_RULES_PACKAGE", source)
	root := t.TempDir()
	sourceFiles, err := library.DraftFiles(source)
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "rules.zip")
	if _, err := Run(Options{Action: "package", Directory: source, File: archive}); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Action: "package", Directory: source, File: archive}); err == nil {
		t.Fatal("archive overwritten")
	}
	t.Setenv("FLASHFLOW_RULES_PACKAGE", archive)
	installed := filepath.Join(root, "installed")
	if _, err := seed.Seed(installed); err != nil {
		t.Fatal(err)
	}
	current, err := library.DraftFiles(installed)
	if err != nil {
		t.Fatal(err)
	}
	if current["base.md"] != sourceFiles["base.md"] {
		t.Fatal("creative text changed")
	}
	store, err := library.NewStore(installed)
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	revision, err := store.Publish(hash, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installed, "formatos", "factory.md"), []byte("# Mudança"), 0600); err != nil {
		t.Fatal(err)
	}
	_, changed, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Action: "restore", Directory: installed, Revision: revision.Revision, ExpectedHash: changed}
	if _, err := Run(opts); err == nil {
		t.Fatal("draft archived without authorization")
	}
	opts.ArchiveAuthorized = true
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	restored, _, err := store.Draft()
	if err != nil || restored["formatos/factory.md"] != sourceFiles["formatos/factory.md"] {
		t.Fatal("restore mismatch", err)
	}
}

func TestLayoutConversionIsPreviewedAndRefusesMetadataLoss(t *testing.T) {
	source, _ := filepath.Abs("../../../creative-rules")
	files, err := library.DraftFiles(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.JoinDocument(files); err == nil {
		t.Fatal("JSON format definitions were dropped")
	}
	compatible := map[string]string{}
	for name, text := range files {
		if filepath.Ext(name) == ".md" {
			compatible[name] = text
		}
	}
	directory := t.TempDir()
	if err := library.WriteDraft(directory, compatible); err != nil {
		t.Fatal(err)
	}
	store, err := library.NewStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	_, before, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Run(Options{Action: "convert", Directory: directory})
	if err != nil {
		t.Fatal(err)
	}
	if preview.(map[string]any)["preview"] != true {
		t.Fatal(preview)
	}
	_, after, err := store.Draft()
	if err != nil || before != after {
		t.Fatal("preview modified the library", err)
	}
	opts := Options{Action: "convert", Directory: directory, ExpectedHash: before, ArchiveAuthorized: true}
	if _, err := Run(opts); err != nil {
		t.Fatal(err)
	}
	_, converted, err := store.Draft()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Action: "split", Directory: directory, ExpectedHash: converted, ArchiveAuthorized: true}); err != nil {
		t.Fatal(err)
	}
}
