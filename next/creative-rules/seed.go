package creativerules

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"flow-batch-automator/desktop/internal/library"
)

// ErrExistingLibrary indicates the target directory already holds custom, legacy, or captured library files.
var ErrExistingLibrary = errors.New("a pasta da biblioteca já contém regras, legado ou capturas existentes e foi preservada")

// BundledFiles returns all seed instruction files (path -> text) from the separately installed creative-rules package.
func BundledFiles() (map[string]string, error) {
	files := make(map[string]string)
	source, err := packageDirectory()
	if err != nil {
		return nil, err
	}
	sourceFS := os.DirFS(source)
	err = fs.WalkDir(sourceFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if p != library.BaseDocument && !strings.HasPrefix(p, "formatos/") {
			return nil
		}
		raw, err := fs.ReadFile(sourceFS, p)
		if err != nil {
			return err
		}
		files[p] = string(raw)
		return nil
	})
	return files, err
}

// Seed installs initial creative rules only when destDir is new or holds an empty uncaptured modular scaffold.
func Seed(destDir string) (bool, error) {
	canSeed, err := isSeedableTarget(destDir)
	if err != nil {
		return false, err
	}
	if !canSeed {
		return false, ErrExistingLibrary
	}
	files, err := BundledFiles()
	if err != nil {
		return false, err
	}
	if err := library.WriteDraft(destDir, files); err != nil {
		return false, fmt.Errorf("falha ao inicializar creative-rules em %s: %w", destDir, err)
	}
	return true, nil
}

func isSeedableTarget(destDir string) (bool, error) {
	info, err := os.Stat(destDir)
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, ErrExistingLibrary
	}
	entries, err := os.ReadDir(destDir)
	if err != nil {
		return false, err
	}
	if len(entries) == 0 {
		return true, nil
	}

	// Reject legacy files or captures.
	for _, entry := range entries {
		name := entry.Name()
		if name == library.LibraryDocument || name == library.LegacyMetadataFile {
			return false, nil
		}
		if name == ".historico" {
			histEntries, hErr := os.ReadDir(filepath.Join(destDir, ".historico"))
			if hErr == nil && len(histEntries) > 0 {
				return false, nil
			}
		}
		if name == library.MetadataFile {
			raw, rErr := os.ReadFile(filepath.Join(destDir, library.MetadataFile))
			if rErr == nil {
				var meta library.InstructionMetadata
				if json.Unmarshal(raw, &meta) == nil && meta.Current != nil {
					return false, nil
				}
			}
		}
	}

	// If draft files already exist, allow seed ONLY if they match EmptyModules verbatim.
	draft, err := library.DraftFiles(destDir)
	if err != nil || len(draft) == 0 {
		return false, nil
	}
	empty := library.EmptyModules()
	for k, v := range draft {
		exp, ok := empty[k]
		if !ok || strings.TrimSpace(v) != strings.TrimSpace(exp) {
			return false, nil
		}
	}
	return true, nil
}

func packageDirectory() (string, error) {
	candidates := []string{}
	if explicit := os.Getenv("FLASHFLOW_RULES_PACKAGE"); explicit != "" {
		candidates = append(candidates, explicit)
	} else {
		if executable, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(executable), "creative-rules"))
		}
		for _, relative := range []string{"creative-rules", "../creative-rules", "../../creative-rules"} {
			if absolute, err := filepath.Abs(relative); err == nil {
				candidates = append(candidates, absolute)
			}
		}
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "base.md")); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", errors.New("Pacote Creative Rules não encontrado. Instale-o separadamente e configure FLASHFLOW_RULES_PACKAGE.")
}
