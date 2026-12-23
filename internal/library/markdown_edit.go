package library

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
)

var markdownEdits sync.Mutex

// SaveMarkdown changes one document without creating metadata or publishing a revision.
func SaveMarkdown(root, path, text, expected string) (Status, error) {
	markdownEdits.Lock()
	defer markdownEdits.Unlock()
	if !IsInstructionPath(path) || !strings.HasSuffix(path, ".md") {
		return Status{}, fmt.Errorf("informe um documento Markdown local")
	}
	files, err := DraftFiles(root)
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
	files[path] = text
	if err := ValidateLibraryFiles(files); err != nil {
		return Status{}, err
	}
	if err := AtomicWrite(filepath.Join(root, filepath.FromSlash(path)), text); err != nil {
		return Status{}, err
	}
	return MarkdownStatus(root)
}
