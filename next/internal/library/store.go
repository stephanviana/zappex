package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Store struct {
	Root string
}

func NewStore(root string) (*Store, error) {
	if err := EnsureDirectory(root); err != nil {
		return nil, err
	}
	created, err := InitializeMetadata(root)
	if err != nil {
		return nil, err
	}
	if created {
		hasExisting := false
		for _, candidate := range []string{LibraryDocument, BaseDocument, "instrucoes", "formatos"} {
			if _, err := os.Lstat(filepath.Join(root, candidate)); err == nil {
				hasExisting = true
				break
			}
		}
		if !hasExisting {
			if err := WriteDraft(root, EmptyModules()); err != nil {
				return nil, err
			}
		}
	}
	if _, err := ReadMetadata(root); err != nil {
		return nil, err
	}
	if err := EnsureDirectory(filepath.Join(root, ".historico")); err != nil {
		return nil, err
	}
	return &Store{Root: root}, nil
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
	files, err := DraftFiles(s.Root)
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

func (s *Store) Status() (Status, error) {
	meta, err := ReadMetadata(s.Root)
	if err != nil {
		return Status{}, err
	}
	files, draftHash, err := s.Draft()
	if err != nil {
		return Status{}, err
	}
	var problem *string
	if err := ValidateLibrary(files, nil); err != nil {
		msg := err.Error()
		problem = &msg
	}
	changed := meta.Current == nil
	if meta.Current != nil {
		rev, rerr := s.Revision(*meta.Current)
		if rerr != nil {
			return Status{}, rerr
		}
		revHash, herr := FilesHash(rev.Files)
		if herr != nil {
			return Status{}, herr
		}
		changed = draftHash != revHash
	}
	fileNames := make([]string, 0, len(files))
	for name := range files {
		fileNames = append(fileNames, name)
	}
	sort.Strings(fileNames)

	format := "files"
	if IsModular(files) {
		format = "modular"
	} else if _, ok := files[LibraryDocument]; ok {
		format = "document"
	}

	return Status{
		LibraryID:  meta.LibraryID,
		Revision:   meta.Current,
		DraftHash:  draftHash,
		Changed:    changed,
		Files:      fileNames,
		Configured: problem == nil,
		Problem:    problem,
		Format:     format,
	}, nil
}

func (s *Store) Catalogue() ([]CatalogueEntry, error) {
	files, _, err := s.Draft()
	if err != nil {
		return nil, err
	}
	return Catalogue(files)
}

func (s *Store) ReadFile(requestedPath, revisionID string) (string, string, error) {
	var files map[string]string
	var err error
	if revisionID != "" {
		var rev Revision
		rev, err = s.Revision(revisionID)
		files = rev.Files
	} else {
		files, _, err = s.Draft()
	}
	if err != nil {
		return "", "", err
	}
	path := requestedPath
	if path == "" {
		path = defaultInstructionPath(files)
	} else if !IsInstructionPath(path) {
		return "", "", fmt.Errorf("use somente arquivos de instruções")
	}
	if text, ok := files[path]; ok {
		return path, text, nil
	}
	resolved, err := ResolvedFiles(files)
	if err == nil {
		if text, ok := resolved[path]; ok {
			return path, text, nil
		}
	}
	return path, "", nil
}

func (s *Store) SaveFile(requestedPath, text, expectedDraftHash string) (Status, error) {
	files, currentHash, err := s.Draft()
	if err != nil {
		return Status{}, err
	}
	if currentHash != expectedDraftHash {
		return Status{}, fmt.Errorf("o rascunho mudou. Atualize a biblioteca antes de continuar")
	}
	path := requestedPath
	if path == "" {
		path = defaultInstructionPath(files)
	}
	if !IsInstructionPath(path) {
		return Status{}, fmt.Errorf("use somente arquivos de instruções")
	}
	if _, hasDoc := files[LibraryDocument]; hasDoc && path != LibraryDocument {
		return Status{}, fmt.Errorf("atualize biblioteca.md; as demais instruções são seções desse documento")
	}
	candidate := make(map[string]string, len(files)+1)
	for k, v := range files {
		candidate[k] = v
	}
	candidate[path] = text
	if err := ValidateLibraryFiles(candidate); err != nil {
		return Status{}, err
	}
	if IsModular(files) {
		if err := ValidateModules(candidate); err != nil {
			return Status{}, err
		}
	} else if path == BaseDocument || strings.HasPrefix(path, "formatos/") {
		return Status{}, fmt.Errorf("use library split antes de mudar o layout da biblioteca")
	}
	if path == LibraryDocument {
		for existing := range files {
			if existing != LibraryDocument {
				return Status{}, fmt.Errorf("converta os arquivos separados antes de salvar biblioteca.md")
			}
		}
		if _, err := DocumentSections(text, legacyLayout()); err != nil {
			return Status{}, err
		}
	}
	if err := WriteDraft(s.Root, map[string]string{path: text}); err != nil {
		return Status{}, err
	}
	return s.Status()
}

func (s *Store) Publish(expectedDraftHash, message string) (Revision, error) {
	files, currentHash, err := s.Draft()
	if err != nil {
		return Revision{}, err
	}
	if currentHash != expectedDraftHash {
		return Revision{}, fmt.Errorf("o rascunho mudou. Atualize a biblioteca antes de continuar")
	}
	if err := ValidateLibrary(files, nil); err != nil {
		return Revision{}, err
	}
	meta, err := ReadMetadata(s.Root)
	if err != nil {
		return Revision{}, err
	}
	createdAt := time.Now().UnixMilli()
	filesDigest, err := FilesHash(files)
	if err != nil {
		return Revision{}, err
	}
	revID, err := RevisionHash(meta.LibraryID, createdAt, message, filesDigest)
	if err != nil {
		return Revision{}, err
	}
	rev := Revision{
		Revision:  revID,
		LibraryID: meta.LibraryID,
		CreatedAt: createdAt,
		Message:   message,
		Files:     files,
	}
	rawRev, err := marshalCompactJSON(rev)
	if err != nil {
		return Revision{}, err
	}
	if err := AtomicWrite(filepath.Join(s.Root, ".historico", revID+".json"), rawRev); err != nil {
		return Revision{}, err
	}
	nextMeta, err := marshalPrettyJSON(InstructionMetadata{
		Version:   1,
		LibraryID: meta.LibraryID,
		Current:   &revID,
	})
	if err != nil {
		return Revision{}, err
	}
	if err := AtomicWrite(filepath.Join(s.Root, MetadataFile), nextMeta+"\n"); err != nil {
		return Revision{}, err
	}
	return rev, nil
}

func defaultInstructionPath(files map[string]string) string {
	if IsModular(files) {
		return BaseDocument
	}
	if _, ok := files[LibraryDocument]; !ok {
		return "instrucoes/rotas.json"
	}
	return LibraryDocument
}
