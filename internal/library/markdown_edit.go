package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var markdownEdits sync.Mutex

// SaveMarkdown changes one document without creating metadata or publishing a revision.
func SaveMarkdown(root, path, text, expected string) (Status, error) {
	return (Store{Root: root}).SaveMarkdown(path, text, expected)
}

func (s Store) SaveMarkdown(path, text, expected string) (Status, error) {
	return s.save(path, text, expected, "")
}

// SaveFormat only edits personal documents or creates a new, unused ID.
func (s Store) SaveFormat(id, text, expected string, create bool) (Status, error) {
	if !formatIDPattern.MatchString(id) {
		return Status{}, fmt.Errorf("use letras minúsculas, números e hífens no identificador")
	}
	mode := "edit"
	if create {
		mode = "create"
	}
	return s.save("formatos/"+id+".md", text, expected, mode)
}

func (s Store) save(path, text, expected, mode string) (Status, error) {
	markdownEdits.Lock()
	defer markdownEdits.Unlock()
	if !IsInstructionPath(path) || !strings.HasSuffix(path, ".md") {
		return Status{}, fmt.Errorf("informe um documento Markdown local")
	}
	catalog, err := s.Catalog()
	files := catalog.Files
	if err != nil {
		return Status{}, err
	}
	hash, err := FilesHash(files)
	if err != nil {
		return Status{}, err
	}
	if hash != expected {
		return Status{}, fmt.Errorf("a biblioteca mudou; leia o contexto antes de editar")
	}
	if mode == "create" && catalog.Sources[path] != "" {
		return Status{}, fmt.Errorf("esse identificador já existe, escolha outro")
	}
	if mode == "edit" && catalog.Sources[path] != "personal" {
		return Status{}, fmt.Errorf("crie uma cópia pessoal para editar o formato oficial")
	}
	if path == BaseDocument || strings.HasPrefix(path, "formatos/") {
		if strings.TrimSpace(text) == "" {
			return Status{}, fmt.Errorf("o documento precisa de instruções")
		}
		if path != BaseDocument && !formatIDPattern.MatchString(strings.TrimSuffix(strings.TrimPrefix(path, "formatos/"), ".md")) {
			return Status{}, fmt.Errorf("identificador de formato inválido")
		}
	}
	files[path] = text
	if err := ValidateLibraryFiles(files); err != nil {
		return Status{}, err
	}
	target := filepath.Join(s.Root, filepath.FromSlash(path))
	if mode == "create" {
		if err := EnsureDirectory(filepath.Dir(target)); err != nil {
			return Status{}, err
		}
		file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return Status{}, err
		}
		_, writeErr := file.WriteString(text)
		closeErr := file.Close()
		if writeErr != nil {
			return Status{}, writeErr
		}
		if closeErr != nil {
			return Status{}, closeErr
		}
	} else if err := AtomicWrite(target, text); err != nil {
		return Status{}, err
	}
	catalog.Sources[path] = "personal"
	return catalog.Status()
}
