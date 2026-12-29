package librarycli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"zappex/internal/library"
)

func Package(files map[string]string, destination string, versions ...string) (any, error) {
	instructions := map[string]string{}
	for path, text := range files {
		if path == library.BaseDocument || strings.HasPrefix(path, "formatos/") && strings.HasSuffix(path, ".md") {
			if strings.Count(path, "/") > 1 {
				return nil, fmt.Errorf("cada formato do pacote precisa estar diretamente em formatos/")
			}
			instructions[path] = text
		}
	}
	files = instructions
	if err := library.ValidateMarkdown(files); err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	names := make([]string, 0, len(files))
	checksums := map[string]string{}
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry, err := archive.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write([]byte(files[name])); err != nil {
			return nil, err
		}
		hash := sha256.Sum256([]byte(files[name]))
		checksums[name] = hex.EncodeToString(hash[:])
	}
	raw, err := json.Marshal(checksums)
	if err != nil {
		return nil, err
	}
	entry, err := archive.Create("checksums.json")
	if err != nil {
		return nil, err
	}
	if _, err := entry.Write(raw); err != nil {
		return nil, err
	}
	if len(versions) > 0 {
		manifest, _ := json.Marshal(map[string]string{"name": "creative-rules", "version": versions[0]})
		entry, err := archive.Create("manifest.json")
		if err != nil {
			return nil, err
		}
		if _, err = entry.Write(manifest); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return writeNew(destination, buffer.Bytes())
}
