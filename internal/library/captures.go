package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Store struct {
	Root        string
	Namespaced  bool
	BaseMode    func() (string, error)
	SetBaseMode func(string) error
	Defaults    func() (map[string]string, error)
}

func marshalCompactJSON(value any) (string, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return strings.TrimSuffix(buffer.String(), "\n"), err
}
func FilesHash(files map[string]string) (string, error) {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([][2]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, [2]string{k, files[k]})
	}
	raw, err := marshalCompactJSON(pairs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:]), nil
}

func RevisionHash(libraryID string, createdAt int64, message, filesDigest string) (string, error) {
	raw, err := marshalCompactJSON([]any{libraryID, createdAt, message, filesDigest})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:]), nil
}

func (s *Store) Draft() (map[string]string, string, error) {
	c, err := s.Catalog()
	files := c.Files
	if err != nil {
		return nil, "", err
	}
	hash, err := FilesHash(files)
	if err != nil {
		return nil, "", err
	}
	return files, hash, nil
}

func (s *Store) Revision(id string) (Revision, error) {
	if !shaHexPattern.MatchString(id) {
		return Revision{}, fmt.Errorf("revisão da biblioteca inválida")
	}
	path := filepath.Join(s.Root, ".historico", id+".json")
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return Revision{}, fmt.Errorf("revisão da biblioteca não encontrada")
	}
	raw, err := ReadText(path, MaxLibraryTotalSize)
	if err != nil {
		return Revision{}, err
	}
	var rev Revision
	if err := json.Unmarshal([]byte(raw), &rev); err != nil {
		return Revision{}, fmt.Errorf("revisão da biblioteca incompatível")
	}
	filesDigest, err := FilesHash(rev.Files)
	if err != nil {
		return Revision{}, err
	}
	computed, err := RevisionHash(rev.LibraryID, rev.CreatedAt, rev.Message, filesDigest)
	if err != nil {
		return Revision{}, err
	}
	if rev.Revision != id || computed != id {
		return Revision{}, fmt.Errorf("a revisão da biblioteca foi alterada fora do histórico")
	}
	return rev, nil
}

func (s *Store) ReadFile(path, revision string) (string, string, error) {
	if path == "" {
		path = BaseDocument
	}
	if !IsInstructionPath(path) {
		return "", "", fmt.Errorf("caminho de instrução inválido")
	}
	var files map[string]string
	var err error
	if revision != "" {
		var captured Revision
		captured, err = s.Revision(revision)
		files = captured.Files
	} else {
		var catalog Catalog
		catalog, err = s.Catalog()
		files = catalog.Files
		if _, exists := files[path]; !exists && strings.HasPrefix(path, "instrucoes/") && !strings.HasPrefix(path, "instrucoes/personal/") {
			qualified := "instrucoes/personal/" + strings.TrimPrefix(path, "instrucoes/")
			if _, ok := files[qualified]; ok {
				path = qualified
			}
		}
		if err == nil && strings.HasPrefix(path, "formatos/") {
			id := strings.TrimSuffix(strings.TrimPrefix(path, "formatos/"), ".md")
			if resolved, resolveErr := catalog.FormatPath(id); resolveErr == nil {
				path = resolved
			}
		}
	}
	if err != nil {
		return "", "", err
	}
	text, ok := files[path]
	if !ok {
		return "", "", fmt.Errorf("documento ausente: %s", path)
	}
	return text, path, nil
}
