package creativerules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"zappex/internal/library"
)

func packageZip(t *testing.T, version string, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	checksums := map[string]string{}
	for path, text := range files {
		entry, err := archive.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256([]byte(text))
		checksums[path] = hex.EncodeToString(hash[:])
	}
	for path, value := range map[string]any{"checksums.json": checksums, "manifest.json": map[string]string{"version": version}} {
		raw, _ := json.Marshal(value)
		entry, err := archive.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestInstallAndUpdateKeepPersonalRulesAndPreviousVersions(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	personal := filepath.Join(home, "biblioteca")
	database := filepath.Join(home, "data.sqlite")
	t.Setenv("ZAPPEX_RULES_PACKAGE", filepath.Join(root, "missing"))
	raw := packageZip(t, "2.0.0", map[string]string{"base.md": "OFFICIAL V1", "formatos/demo.md": "# Official V1"})
	preview, err := PreviewPackage(raw)
	if err != nil || preview.Version != "2.0.0" || preview.FormatCount != 1 {
		t.Fatal(preview, err)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatal("preview initialized storage")
	}
	if _, err := InstallPackage(home, personal, database, raw, "wrong"); err == nil {
		t.Fatal("changed package accepted")
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatal("invalid package initialized storage")
	}
	first, err := InstallPackage(home, personal, database, raw, preview.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if err := library.WriteDraft(personal, map[string]string{"base.md": "PERSONAL BASE", "formatos/demo.md": "# My personal copy"}); err != nil {
		t.Fatal(err)
	}
	store := Store(personal, database)
	captured, err := store.SelectedMarkdown([]string{"official/demo", "personal/demo"})
	if err != nil {
		t.Fatal(err)
	}
	updated := packageZip(t, "2.1.0", map[string]string{"base.md": "OFFICIAL V2", "formatos/demo.md": "# Official V2", "formatos/new.md": "# New"})
	next, err := PreviewPackage(updated)
	if err != nil {
		t.Fatal(err)
	}
	second, err := InstallPackage(home, personal, database, updated, next.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path {
		t.Fatal("previous package overwritten")
	}
	current, err := CurrentPackage(personal, database)
	if err != nil || current.Version != "2.1.0" || current.Hash != next.Hash || !current.Managed {
		t.Fatal(current, err)
	}
	catalog, err := Store(personal, database).Catalog()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := catalog.Entries()
	if err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	if catalog.Files["formatos/personal/demo.md"] != "# My personal copy" || catalog.Files["formatos/official/demo.md"] != "# Official V2" {
		t.Fatal(catalog.Files)
	}
	if captured["formatos/official/demo.md"] != "# Official V1" || captured["formatos/personal/demo.md"] != "# My personal copy" {
		t.Fatal("capture changed")
	}
	if raw, err := os.ReadFile(filepath.Join(first.Path, "formatos/demo.md")); err != nil || string(raw) != "# Official V1" {
		t.Fatal("previous package modified", err)
	}
	if _, err := InstallPackage(home, personal, database, []byte("invalid"), next.Hash); err == nil {
		t.Fatal("invalid ZIP accepted")
	}
	after, err := CurrentPackage(personal, database)
	if err != nil || after.Hash != current.Hash {
		t.Fatal("failed update replaced active package", after, err)
	}
}

func TestPackageArchiveRejectsDuplicatedPathsAndBadChecksums(t *testing.T) {
	raw := packageZip(t, "2.0.0", map[string]string{"base.md": "Rules", "formatos/demo.md": "# Demo"})
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"duplicate", "checksum", "version"} {
		t.Run(scenario, func(t *testing.T) {
			var buffer bytes.Buffer
			writer := zip.NewWriter(&buffer)
			for _, file := range reader.File {
				body, err := reader.Open(file.Name)
				if err != nil {
					t.Fatal(err)
				}
				content := new(bytes.Buffer)
				_, err = content.ReadFrom(body)
				body.Close()
				if err != nil {
					t.Fatal(err)
				}
				data := content.Bytes()
				if scenario == "checksum" && file.Name == "base.md" {
					data = []byte("Changed")
				}
				if scenario == "version" && file.Name == "manifest.json" {
					data = []byte(`{"version":"../wrong"}`)
				}
				entry, _ := writer.Create(file.Name)
				_, _ = entry.Write(data)
			}
			if scenario == "duplicate" {
				entry, _ := writer.Create("base.md")
				_, _ = entry.Write([]byte("Duplicate"))
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := PreviewPackage(buffer.Bytes()); err == nil {
				t.Fatal("invalid archive accepted")
			}
		})
	}
}
