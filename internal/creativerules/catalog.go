package creativerules

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"zappex/internal/library"

	"zappex/internal/appenv"
)

// Store reads the optional distribution on demand. Never discover rules from
// an arbitrary working directory when opening a project or starting the app.
func Store(root string) *library.Store {
	return &library.Store{Root: root, Defaults: func() (map[string]string, error) {
		source := appenv.Get("ZAPPEX_RULES_PACKAGE")
		if source == "" {
			executable, err := os.Executable()
			if err != nil {
				return nil, err
			}
			source = filepath.Join(filepath.Dir(executable), "creative-rules")
			if _, err := os.Stat(filepath.Join(source, library.BaseDocument)); errors.Is(err, os.ErrNotExist) {
				return nil, nil
			}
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
