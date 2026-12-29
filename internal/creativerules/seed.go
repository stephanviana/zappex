package creativerules

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"zappex/internal/library"

	"zappex/internal/appenv"
)

// ErrExistingLibrary indicates the target directory already holds custom, legacy, or captured library files.
var ErrExistingLibrary = errors.New("a pasta da biblioteca já contém regras, legado ou capturas existentes e foi preservada")

// BundledFiles returns all seed instruction files (path -> text) from the separately installed creative-rules package.
func BundledFiles() (map[string]string, error) {
	source, err := packageDirectory()
	if err != nil {
		return nil, err
	}
	return packageFiles(source)
}

func packageFiles(source string) (map[string]string, error) {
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
			if entry.UncompressedSize64 > uint64(library.MaxLibraryTotalSize)+65536-total {
				return nil, errors.New("Pacote Creative Rules excede o limite.")
			}
			total += entry.UncompressedSize64
		}
		requiresChecksums = true
		sourceFS = archive
	}
	return packageFSFiles(sourceFS, requiresChecksums)
}

func packageFSFiles(sourceFS fs.FS, requiresChecksums bool) (map[string]string, error) {
	files := make(map[string]string)
	checksums, err := readChecksums(sourceFS, requiresChecksums)
	if err != nil {
		return nil, err
	}
	remaining := int64(library.MaxLibraryTotalSize)
	err = fs.WalkDir(sourceFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == "." || p == "formatos" {
				return nil
			}
			if strings.HasPrefix(p, "formatos/") {
				if checksums != nil && !requiresChecksums {
					return fs.SkipDir
				}
				return errors.New("Cada formato precisa estar diretamente em formatos/.")
			}
			return fs.SkipDir
		}
		if p == "formatos" || (p == "checksums.json" && !d.Type().IsRegular()) {
			return errors.New("Estrutura inválida no pacote Creative Rules.")
		}
		if p != library.BaseDocument && !strings.HasPrefix(p, "formatos/") {
			return nil
		}
		// Installed package manifests select the exact official release. Preserve
		// unrelated files on disk without exposing old formats in the catalog.
		if checksums != nil && !requiresChecksums && checksums[p] == "" {
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("O pacote deve conter arquivos regulares.")
		}
		if len(files) >= library.MaxLibraryFileCount {
			return errors.New("O pacote excede o limite de arquivos.")
		}
		file, err := sourceFS.Open(p)
		if err != nil {
			return err
		}
		limit := min(remaining, int64(library.MaxModularFileSize))
		raw, err := io.ReadAll(io.LimitReader(file, limit+1))
		file.Close()
		if int64(len(raw)) > limit {
			return errors.New("Arquivo do pacote excede o limite.")
		}
		if err != nil {
			return err
		}
		remaining -= int64(len(raw))
		files[p] = string(raw)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if checksums != nil {
		if len(checksums) != len(files) {
			return nil, errors.New("Manifesto de checksums inválido.")
		}
		for name, text := range files {
			hash := sha256.Sum256([]byte(text))
			if checksums[name] != hex.EncodeToString(hash[:]) {
				return nil, errors.New("O pacote Creative Rules difere dos checksums registrados.")
			}
		}
	}
	if err := library.ValidateMarkdown(files); err != nil {
		return nil, err
	}
	return files, nil
}

func SeedFromSource(dest, source string) (bool, error) {
	if source == "" {
		return false, errors.New("instale um pacote Creative Rules antes de copiar as regras")
	}
	canSeed, err := isSeedableTarget(dest)
	if err != nil {
		return false, err
	}
	if !canSeed {
		return false, ErrExistingLibrary
	}
	files, err := packageFiles(source)
	if err != nil {
		return false, err
	}
	if err = library.WriteDraft(dest, files); err != nil {
		return false, err
	}
	return true, nil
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

	// Existing content is preserved. Only the empty Markdown scaffold can be seeded.
	files, err := library.DraftFiles(destDir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Name() != library.BaseDocument && entry.Name() != "formatos" {
			return false, nil
		}
	}
	for _, text := range files {
		if strings.TrimSpace(text) != "" {
			return false, nil
		}
	}
	return true, nil
}

func packageDirectory() (string, error) {
	candidates := []string{}
	if explicit := appenv.Get("ZAPPEX_RULES_PACKAGE"); explicit != "" {
		candidates = append(candidates, explicit)
	} else {
		if executable, err := os.Executable(); err == nil {
			source, err := BundledPackageSource(filepath.Dir(executable))
			if err != nil {
				return "", err
			}
			if source != "" {
				candidates = append(candidates, source)
			}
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
	return "", errors.New("Pacote Creative Rules não encontrado. Instale-o separadamente e configure ZAPPEX_RULES_PACKAGE.")
}
