package creativerules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"zappex/internal/library"
)

func TestInstalledManifestIgnoresStaleFilesWithoutDeletingThem(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{"base.md": "Regras", "formatos/current.md": "# Atual"}
	if err := library.WriteDraft(root, files); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, "formatos", "old.md")
	if err := os.WriteFile(old, []byte("# Antigo personalizado"), 0600); err != nil {
		t.Fatal(err)
	}
	checksums := map[string]string{}
	for path, text := range files {
		hash := sha256.Sum256([]byte(text))
		checksums[path] = hex.EncodeToString(hash[:])
	}
	raw, _ := json.Marshal(checksums)
	if err := os.WriteFile(filepath.Join(root, "checksums.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	actual, err := packageFiles(root)
	if err != nil || len(actual) != 2 || actual["formatos/old.md"] != "" {
		t.Fatal(actual, err)
	}
	if raw, err := os.ReadFile(old); err != nil || string(raw) != "# Antigo personalizado" {
		t.Fatal("old file changed", err)
	}
	if err := os.WriteFile(filepath.Join(root, "formatos", "current.md"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := packageFiles(root); err == nil {
		t.Fatal("modified official file accepted")
	}
	if err := os.Remove(filepath.Join(root, "formatos", "current.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := packageFiles(root); err == nil {
		t.Fatal("missing official file accepted")
	}
}

func TestMalformedChecksumManifestDoesNotFallBackToUnlistedFiles(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `{"../base.md":"bad"}`, `{"base.md":"abcd"}`} {
		t.Run(raw, func(t *testing.T) {
			root := t.TempDir()
			if err := library.WriteDraft(root, map[string]string{"base.md": "Rules", "formatos/valid.md": "# Valid"}); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "checksums.json"), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := packageFiles(root); err == nil {
				t.Fatal("malformed manifest accepted")
			}
		})
	}
}
