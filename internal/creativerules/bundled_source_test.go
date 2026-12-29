package creativerules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"zappex/internal/library"
)

func TestBundledArchiveSupersedesLegacyFolderWithoutChangingIt(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "creative-rules")
	if err := library.WriteDraft(legacy, map[string]string{"base.md": "My edited base", "formatos/old.md": "# My old edited format"}); err != nil {
		t.Fatal(err)
	}
	original, err := BundledPackageSource(root)
	if err != nil || original != legacy {
		t.Fatal(original, err)
	}
	filename := "creative-rules-2.1.0-abcdef123456.zip"
	raw := packageZip(t, "2.1.0", map[string]string{"base.md": "New base", "formatos/current.md": "# New format"})
	if err := os.WriteFile(filepath.Join(root, filename), raw, 0600); err != nil {
		t.Fatal(err)
	}
	pointer, _ := json.Marshal(map[string]string{"file": filename})
	if err := os.WriteFile(filepath.Join(root, "creative-rules-package.json"), pointer, 0600); err != nil {
		t.Fatal(err)
	}
	source, err := BundledPackageSource(root)
	if err != nil || source != filepath.Join(root, filename) {
		t.Fatal(source, err)
	}
	files, err := packageFiles(source)
	if err != nil || len(files) != 2 || files["formatos/current.md"] != "# New format" {
		t.Fatal(files, err)
	}
	for path, want := range map[string]string{"base.md": "My edited base", "formatos/old.md": "# My old edited format"} {
		actual, err := os.ReadFile(filepath.Join(legacy, path))
		if err != nil || string(actual) != want {
			t.Fatal("legacy text changed", path, err)
		}
	}
}

func TestInvalidBundledDescriptorDoesNotSilentlyUseOldFolder(t *testing.T) {
	for _, file := range []string{"../rules.zip", "C:\\rules.zip", "missing.zip", "creative-rules-missing.zip"} {
		t.Run(file, func(t *testing.T) {
			root := t.TempDir()
			raw, _ := json.Marshal(map[string]string{"file": file})
			if err := os.WriteFile(filepath.Join(root, "creative-rules-package.json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := BundledPackageSource(root); err == nil {
				t.Fatal("invalid selection accepted")
			}
		})
	}
}
