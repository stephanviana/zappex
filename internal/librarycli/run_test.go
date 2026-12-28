package librarycli

import (
	"os"
	"path/filepath"
	"testing"

	seed "flashflow/internal/creativerules"
	"flashflow/internal/library"
)

func TestIndependentPackageInstallAndRestore(t *testing.T) {
	source, _ := filepath.Abs("../../creative-rules")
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
	t.Setenv("FLASHFLOW_HOME", root)
	t.Setenv("FLASHFLOW_LIBRARY_DIR", "")
	t.Setenv("LIBRARY_DIR", "")
	result, err := Run(Options{Action: "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	formats := result.([]library.CatalogueEntry)
	if len(formats) == 0 || formats[0].Source != "official" {
		t.Fatal(formats)
	}
	if _, err := os.Stat(filepath.Join(root, "biblioteca")); !os.IsNotExist(err) {
		t.Fatal("catalog created library")
	}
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

	entries, err := os.ReadDir(installed)
	if err != nil || len(entries) != 2 {
		t.Fatal("unexpected auxiliary files", entries, err)
	}
	for _, action := range []string{"validate", "status", "catalog"} {
		if _, err := Run(Options{Action: action, Directory: installed}); err != nil {
			t.Fatal(action, err)
		}
	}
	if _, err := Run(Options{Action: "restore", Directory: installed}); err == nil {
		t.Fatal("removed action accepted")
	}
}
