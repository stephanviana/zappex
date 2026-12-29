package creativerules

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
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
