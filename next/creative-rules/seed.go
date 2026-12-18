package creativerules

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	requiresChecksums := false
	var sourceFS fs.FS = os.DirFS(source)
	if info, err := os.Stat(source); err == nil && info.Mode().IsRegular() {
		archive, err := zip.OpenReader(source)
		if err != nil {
			return nil, err
		}
		defer archive.Close()
		var total uint64
		for _, entry := range archive.File {
			total += entry.UncompressedSize64
			if total > uint64(library.MaxLibraryTotalSize)+65536 {
				return nil, errors.New("Pacote Creative Rules excede o limite.")
			}
		}
		requiresChecksums = true
		sourceFS = archive
	}
	err = fs.WalkDir(sourceFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if p != library.BaseDocument && !strings.HasPrefix(p, "formatos/") {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("O pacote deve conter arquivos regulares.")
		}
		file, err := sourceFS.Open(p)
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(file, library.MaxLibraryTotalSize+1))
		file.Close()
		if len(raw) > library.MaxLibraryTotalSize {
			return errors.New("Arquivo do pacote excede o limite.")
		}
		if err != nil {
			return err
		}
		files[p] = string(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	checksumRaw, checksumErr := fs.ReadFile(sourceFS, "checksums.json")
	if requiresChecksums && checksumErr != nil {
		return nil, errors.New("O ZIP da Creative Rules precisa incluir checksums.json.")
	}
	if raw, readErr := checksumRaw, checksumErr; readErr == nil {
		var checksums map[string]string
		if json.Unmarshal(raw, &checksums) != nil || len(checksums) != len(files) {
			return nil, errors.New("Manifesto de checksums inválido.")
		}
		for name, text := range files {
			hash := sha256.Sum256([]byte(text))
			if checksums[name] != hex.EncodeToString(hash[:]) {
				return nil, errors.New("O pacote Creative Rules difere dos checksums registrados.")
			}
		}
	}
	if err := library.ValidateLibrary(files, nil); err != nil {
		return nil, err
	}
	return files, nil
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
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(candidate), ".zip") {
			return candidate, nil
		}
		if info, err := os.Stat(filepath.Join(candidate, "base.md")); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", errors.New("Pacote Creative Rules não encontrado. Instale-o separadamente e configure FLASHFLOW_RULES_PACKAGE.")
}
