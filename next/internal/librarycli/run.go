package librarycli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"flow-batch-automator/desktop/internal/library"
)

type Options struct {
	Action            string
	Directory         string
	File              string
	Revision          string
	ExpectedHash      string
	ArchiveAuthorized bool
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
	store := &library.Store{Root: options.Directory}
	switch options.Action {
	case "init":
		entries, err := os.ReadDir(options.Directory)
		if err == nil && len(entries) > 0 {
			return nil, errors.New("Escolha uma pasta nova ou vazia para inicializar.")
		}
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		initialized, err := library.NewStore(options.Directory)
		if err != nil {
			return nil, err
		}
		return initialized.Status()
	case "validate", "catalog", "package":
		files, err := library.DraftFiles(options.Directory)
		if err != nil {
			return nil, err
		}
		if err := library.ValidateLibrary(files, nil); err != nil {
			return nil, err
		}
		if options.Action == "catalog" {
			return library.Catalogue(files)
		}
		if options.Action == "package" {
			return Package(files, options.File)
		}
		hash, err := library.FilesHash(files)
		return map[string]any{"valid": err == nil, "hash": hash}, err
	case "status":
		return store.Status()
	case "history":
		return store.History()
	case "capture":
		return store.Publish(options.ExpectedHash, "Captura solicitada pela CLI")
	case "export":
		contents, err := store.ExportBackup()
		if err != nil {
			return nil, err
		}
		raw, err := json.MarshalIndent(contents, "", "  ")
		if err != nil {
			return nil, err
		}
		return writeNew(options.File, raw)
	case "split", "convert":
		files, hash, err := store.Draft()
		if err != nil {
			return nil, err
		}
		var converted map[string]string
		if options.Action == "split" {
			converted, err = library.SplitDocument(files)
		} else {
			converted, err = library.JoinDocument(files)
		}
		if err != nil {
			return nil, err
		}
		if !options.ArchiveAuthorized {
			return map[string]any{"preview": true, "files": converted, "expectedHash": hash}, nil
		}
		if hash != options.ExpectedHash {
			return nil, errors.New("O rascunho mudou. Confira o hash antes de aplicar a conversão.")
		}
		contents, err := store.ExportBackup()
		if err != nil {
			return nil, err
		}
		contents.Draft = converted
		raw, err := json.Marshal(contents)
		if err != nil {
			return nil, err
		}
		return store.ImportBackup(raw, options.ExpectedHash)
	case "import", "restore":
		if !options.ArchiveAuthorized {
			return nil, errors.New("Esta operação arquiva o rascunho atual em .rascunhos. Use --archive-authorized somente após autorização explícita para esse arquivo local.")
		}
		var raw []byte
		if options.Action == "import" {
			file, err := os.Open(options.File)
			if err != nil {
				return nil, err
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
				return nil, errors.New("Arquivo de biblioteca inválido ou maior que 64 MB.")
			}
			raw, err = os.ReadFile(options.File)
			if err != nil {
				return nil, err
			}
		} else {
			revision, err := store.Revision(options.Revision)
			if err != nil {
				return nil, err
			}
			contents, err := store.ExportBackup()
			if err != nil {
				return nil, err
			}
			contents.Draft = revision.Files
			raw, err = json.Marshal(contents)
			if err != nil {
				return nil, err
			}
		}
		return store.ImportBackup(raw, options.ExpectedHash)
	default:
		return nil, errors.New("Ação disponível deve ser init, status, validate, catalog, history, capture, package, export, import, restore, split ou convert.")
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
	closeErr := file.Close()
	if err != nil {
		return nil, err
	}
	return map[string]any{"file": path, "bytes": len(raw)}, closeErr
}
