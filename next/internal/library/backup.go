package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/google/uuid"
)

var revisionFilePattern = regexp.MustCompile(`^[a-f0-9]{64}\.json$`)

func (s *Store) History() ([]Revision, error) {
	meta, err := ReadMetadata(s.Root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.Root, ".historico"))
	if err != nil {
		return nil, err
	}
	var out []Revision
	for _, entry := range entries {
		if !revisionFilePattern.MatchString(entry.Name()) {
			continue
		}
		id := entry.Name()[:64]
		rev, rerr := s.Revision(id)
		if rerr != nil {
			return nil, rerr
		}
		if rev.LibraryID == meta.LibraryID {
			out = append(out, rev)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, nil
}

func (s *Store) ExportBackup() (Backup, error) {
	meta, err := ReadMetadata(s.Root)
	if err != nil {
		return Backup{}, err
	}
	history, err := s.History()
	if err != nil {
		return Backup{}, err
	}
	draft, _, err := s.Draft()
	if err != nil {
		return Backup{}, err
	}
	if history == nil {
		history = []Revision{}
	}
	return Backup{
		Version:   1,
		LibraryID: meta.LibraryID,
		Current:   meta.Current,
		Revisions: history,
		Draft:     draft,
	}, nil
}

func (s *Store) ImportBackup(raw []byte, expectedDraftHash string) (Status, error) {
	_, currentHash, err := s.Draft()
	if err != nil {
		return Status{}, err
	}
	if currentHash != expectedDraftHash {
		return Status{}, fmt.Errorf("o rascunho mudou. Atualize a biblioteca antes de continuar")
	}
	var backup Backup
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&backup); err != nil {
		return Status{}, fmt.Errorf("arquivo de backup da biblioteca inválido")
	}
	if backup.Version != 1 {
		return Status{}, fmt.Errorf("versão de backup incompatível")
	}
	if _, err := uuid.Parse(backup.LibraryID); err != nil {
		return Status{}, fmt.Errorf("libraryId de backup inválido")
	}
	if len(backup.Revisions) > 500 {
		return Status{}, fmt.Errorf("histórico de backup excede o limite")
	}
	ids := map[string]bool{}
	for _, rev := range backup.Revisions {
		if rev.LibraryID != backup.LibraryID || ids[rev.Revision] {
			return Status{}, fmt.Errorf("histórico de backup inconsistente")
		}
		filesDigest, ferr := FilesHash(rev.Files)
		if ferr != nil {
			return Status{}, ferr
		}
		computed, herr := RevisionHash(rev.LibraryID, rev.CreatedAt, rev.Message, filesDigest)
		if herr != nil || computed != rev.Revision {
			return Status{}, fmt.Errorf("histórico de backup inconsistente")
		}
		ids[rev.Revision] = true
	}
	if backup.Current != nil && !ids[*backup.Current] {
		return Status{}, fmt.Errorf("backup sem a revisão publicada")
	}
	filtered := map[string]string{}
	for path, text := range backup.Draft {
		if IsInstructionPath(path) {
			filtered[path] = text
		}
	}
	if err := ValidateLibraryFiles(filtered); err != nil {
		return Status{}, err
	}
	if err := ValidateLibrary(filtered, nil); err != nil {
		return Status{}, err
	}
	for _, rev := range backup.Revisions {
		revPath := filepath.Join(s.Root, ".historico", rev.Revision+".json")
		if _, err := os.Lstat(revPath); os.IsNotExist(err) {
			rawRev, merr := marshalCompactJSON(rev)
			if merr != nil {
				return Status{}, merr
			}
			if werr := AtomicWrite(revPath, rawRev); werr != nil {
				return Status{}, werr
			}
		} else if _, err := s.Revision(rev.Revision); err != nil {
			return Status{}, err
		}
	}
	if err := s.replaceDraft(filtered); err != nil {
		return Status{}, err
	}
	metaJSON, err := marshalPrettyJSON(InstructionMetadata{
		Version:   1,
		LibraryID: backup.LibraryID,
		Current:   backup.Current,
	})
	if err != nil {
		return Status{}, err
	}
	if err := AtomicWrite(filepath.Join(s.Root, MetadataFile), metaJSON+"\n"); err != nil {
		return Status{}, err
	}
	return s.Status()
}

func (s *Store) replaceDraft(files map[string]string) error {
	archive := filepath.Join(s.Root, ".rascunhos", uuid.NewString())
	if err := EnsureDirectory(archive); err != nil {
		return err
	}
	staged := filepath.Join(archive, ".novo")
	if err := EnsureDirectory(staged); err != nil {
		return err
	}
	if err := WriteDraft(staged, files); err != nil {
		return err
	}
	var archived []string
	var installed []string
	rollback := func() {
		for _, item := range installed {
			_ = os.Rename(filepath.Join(s.Root, item), filepath.Join(staged, item))
		}
		for _, item := range archived {
			_ = os.Rename(filepath.Join(archive, item), filepath.Join(s.Root, item))
		}
	}
	for _, item := range []string{LibraryDocument, BaseDocument, "instrucoes", "formatos"} {
		src := filepath.Join(s.Root, item)
		if _, err := os.Lstat(src); err == nil {
			if err := os.Rename(src, filepath.Join(archive, item)); err != nil {
				rollback()
				return err
			}
			archived = append(archived, item)
		}
		newPath := filepath.Join(staged, item)
		if _, err := os.Lstat(newPath); err == nil {
			if err := os.Rename(newPath, src); err != nil {
				rollback()
				return err
			}
			installed = append(installed, item)
		}
	}
	return nil
}
