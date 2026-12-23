package creativerules

import (
	"os"
	"path/filepath"
	"testing"

	"flashflow/internal/library"
)

func TestSeedBehaviorAndPreservation(t *testing.T) {
	files, err := BundledFiles()
	if err != nil {
		t.Fatalf("bundled files: %v", err)
	}
	if len(files) < 10 {
		t.Fatalf("expected base.md + format definitions, got %d files", len(files))
	}

	// 1. Fresh folder seeds cleanly and passes library validation.
	dest := filepath.Join(t.TempDir(), "fresh-lib")
	seeded, err := Seed(dest)
	if err != nil || !seeded {
		t.Fatalf("seed fresh dir failed: seeded=%v err=%v", seeded, err)
	}
	for _, path := range []string{library.MetadataFile, ".historico", "formatos/full-pov.json"} {
		if _, err := os.Stat(filepath.Join(dest, path)); !os.IsNotExist(err) {
			t.Fatalf("seed wrote auxiliary file %s: %v", path, err)
		}
	}
	status, err := library.MarkdownStatus(dest)
	if err != nil || !status.Configured || status.Problem != nil {
		t.Fatalf("seeded library should be valid and configured, got %#v err=%v", status, err)
	}

	// 2. Re-seeding over non-empty rules MUST preserve local files and return ErrExistingLibrary.
	if seeded2, err := Seed(dest); err == nil || seeded2 {
		t.Fatalf("expected ErrExistingLibrary when reseeding populated dir, got seeded=%v err=%v", seeded2, err)
	}

	// 3. Empty modular scaffold without captures CAN be seeded cleanly.
	scaffoldDir := filepath.Join(t.TempDir(), "scaffold-lib")
	if err := library.WriteDraft(scaffoldDir, map[string]string{library.BaseDocument: ""}); err != nil {
		t.Fatalf("write empty scaffold: %v", err)
	}
	seeded3, err := Seed(scaffoldDir)
	if err != nil || !seeded3 {
		t.Fatalf("expected empty modular scaffold to accept seed, got seeded=%v err=%v", seeded3, err)
	}

	// 4. Legacy library directory must never be touched.
	legacyDir := filepath.Join(t.TempDir(), "legacy-lib")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, library.LibraryDocument), []byte("legacy content"), 0o600); err != nil {
		t.Fatalf("write legacy doc: %v", err)
	}
	if _, err := Seed(legacyDir); err == nil {
		t.Fatal("expected legacy library directory to refuse seed")
	}
}
