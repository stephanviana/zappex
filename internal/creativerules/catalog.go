package creativerules

import (
	"errors"
	"fmt"
	"os"

	"zappex/internal/library"
	"zappex/internal/paths"
)

// Store reads the optional distribution on demand. Never discover rules from
// an arbitrary working directory when opening a project or starting the app.
func Store(root string, databasePaths ...string) *library.Store {
	databasePath := ""
	if len(databasePaths) > 0 {
		databasePath = databasePaths[0]
	}
	if databasePath == "" {
		if resolved, err := paths.Resolve(); err == nil {
			databasePath = resolved.DatabasePath
		}
	}
	return &library.Store{Root: root, Namespaced: true, BaseMode: func() (string, error) { return readBaseMode(databasePath, root) }, SetBaseMode: func(mode string) error { return writeBaseMode(databasePath, root, mode) }, Defaults: func() (map[string]string, error) {
		source, err := PackageSource(root, databasePath)
		if err != nil {
			return nil, err
		}
		if source == "" {
			return nil, nil
		}
		if info, err := os.Stat(source); err == nil && info.IsDir() {
			if personal, err := os.Stat(root); err == nil && os.SameFile(info, personal) {
				return nil, errors.New("Use pastas diferentes para o pacote oficial e a biblioteca pessoal.")
			}
		}
		files, err := packageFiles(source)
		if err != nil {
			return nil, fmt.Errorf("falha ao ler o pacote Creative Rules: %w", err)
		}
		return files, nil
	}}
}
