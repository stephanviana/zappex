package librarycli

import (
	"errors"
	"flashflow/internal/library"
	"os"
	"path/filepath"
)

type Options struct {
	Action    string
	Directory string
	File      string
}

func Run(options Options) (any, error) {
	if options.Directory == "" {
		options.Directory = os.Getenv("FLASHFLOW_LIBRARY_DIR")
	}
	if options.Directory == "" {
		options.Directory = os.Getenv("LIBRARY_DIR")
	}
	if options.Directory == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		options.Directory = filepath.Join(home, ".flashflow", "biblioteca")
	}
	switch options.Action {
	case "init":
		entries, err := os.ReadDir(options.Directory)
		if err == nil && len(entries) > 0 {
			return nil, errors.New("Escolha uma pasta nova ou vazia para inicializar.")
		}
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := library.WriteDraft(options.Directory, map[string]string{library.BaseDocument: ""}); err != nil {
			return nil, err
		}
		return library.MarkdownStatus(options.Directory)
	case "status":
		return library.MarkdownStatus(options.Directory)
	case "validate", "catalog", "package":
		files, err := library.DraftFiles(options.Directory)
		if err != nil {
			return nil, err
		}
		if err := library.ValidateMarkdown(files); err != nil {
			return nil, err
		}
		if options.Action == "catalog" {
			return library.MarkdownCatalogue(files)
		}
		if options.Action == "package" {
			return Package(files, options.File)
		}
		hash, err := library.FilesHash(files)
		return map[string]any{"valid": err == nil, "hash": hash}, err
	default:
		return nil, errors.New("Ação disponível deve ser init, status, validate, catalog ou package. Capturas de pedidos ficam no SQLite.")
	}
}

func writeNew(path string, raw []byte) (any, error) {
	if path == "" {
		return nil, errors.New("Informe --file com o destino.")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	_, err = file.Write(raw)
	closed := file.Close()
	if err != nil {
		return nil, err
	}
	return map[string]any{"file": path, "bytes": len(raw)}, closed
}
