package librarycli

import (
	"errors"
	"os"
	"zappex/internal/creativerules"
	"zappex/internal/library"
	"zappex/internal/paths"
)

type Options struct {
	Action    string
	Directory string
	File      string
}

func Run(options Options) (any, error) {
	explicit := options.Directory != ""
	if !explicit {
		resolved, err := paths.Resolve()
		if err != nil {
			return nil, err
		}
		options.Directory = resolved.LibraryDir
	}
	store := &library.Store{Root: options.Directory}
	if !explicit && options.Action != "init" && options.Action != "package" {
		store = creativerules.Store(options.Directory)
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
	case "validate", "catalog", "status", "package":
		catalog, err := store.Catalog()
		if err != nil {
			return nil, err
		}
		if options.Action == "status" {
			return catalog.Status()
		}
		files := catalog.Files
		if err := library.ValidateMarkdown(files); err != nil {
			return nil, err
		}
		if options.Action == "catalog" {
			return catalog.Entries()
		}
		if options.Action == "package" {
			info, err := creativerules.DescribePackage(os.DirFS(options.Directory), files)
			if err != nil {
				return nil, err
			}
			return Package(files, options.File, info.Version)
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
