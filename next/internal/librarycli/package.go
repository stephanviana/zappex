package librarycli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flow-batch-automator/desktop/internal/library"
	"sort"
)

func Package(files map[string]string, destination string) (any, error) {
	if !library.IsModular(files) {
		return nil, errors.New("O ZIP de distribuição exige base.md e formatos. Use export para bibliotecas legadas.")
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
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return writeNew(destination, buffer.Bytes())
}
