package creativerules

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"zappex/internal/library"

	"zappex/internal/appenv"
)

var packageInstalls sync.Mutex

func isMissing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// A selected package takes precedence over the bundled distribution. Reads
// never create directories or change the selected version.
func PackageSource(personal, database string) (string, error) {
	selected, err := readPreference(database, personal, "package-path")
	if err != nil {
		return "", err
	}
	if selected != "" {
		return selected, nil
	}
	if configured := appenv.Get("ZAPPEX_RULES_PACKAGE"); configured != "" {
		return configured, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return BundledPackageSource(filepath.Dir(executable))
}

func CurrentPackage(personal, database string) (PackageInfo, error) {
	source, err := PackageSource(personal, database)
	if err != nil {
		return PackageInfo{}, err
	}
	if source == "" {
		return PackageInfo{}, nil
	}
	files, err := packageFiles(source)
	if err != nil {
		return PackageInfo{}, err
	}
	var sourceFS fs.FS = os.DirFS(source)
	if stat, err := os.Stat(source); err == nil && stat.Mode().IsRegular() {
		archive, err := zip.OpenReader(source)
		if err != nil {
			return PackageInfo{}, err
		}
		defer archive.Close()
		sourceFS = archive
	}
	info, err := DescribePackage(sourceFS, files)
	if err != nil {
		return PackageInfo{}, err
	}
	selected, err := readPreference(database, personal, "package-path")
	if err != nil {
		return PackageInfo{}, err
	}
	info.Path, info.Managed = source, selected != ""
	return info, nil
}

func PreviewPackage(raw []byte) (PackageInfo, error) {
	inspected, err := inspectArchive(raw)
	return inspected.info, err
}

func InstallPackage(home, personal, database string, raw []byte, expectedHash string) (PackageInfo, error) {
	packageInstalls.Lock()
	defer packageInstalls.Unlock()
	inspected, err := inspectArchive(raw)
	if err != nil {
		return PackageInfo{}, err
	}
	if inspected.info.Hash != expectedHash {
		return PackageInfo{}, fmt.Errorf("o pacote mudou; selecione o arquivo novamente")
	}
	parent := filepath.Join(home, "rules-packages")
	if err := library.EnsureDirectory(parent); err != nil {
		return PackageInfo{}, err
	}
	target, err := os.MkdirTemp(parent, inspected.info.Hash[:12]+"-")
	if err != nil {
		return PackageInfo{}, err
	}
	installed := false
	defer func() {
		if !installed {
			_ = os.RemoveAll(target)
		}
	}()
	if err = library.WriteDraft(target, inspected.files); err != nil {
		return PackageInfo{}, err
	}
	checksums := map[string]string{}
	for path, text := range inspected.files {
		hash := sha256.Sum256([]byte(text))
		checksums[path] = hex.EncodeToString(hash[:])
	}
	manifest := struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{"creative-rules", inspected.info.Version}
	for path, value := range map[string]any{"checksums.json": checksums, "manifest.json": manifest} {
		encoded, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return PackageInfo{}, err
		}
		if err = os.WriteFile(filepath.Join(target, path), append(encoded, '\n'), 0600); err != nil {
			return PackageInfo{}, err
		}
	}
	verified, err := packageFiles(target)
	if err != nil {
		return PackageInfo{}, err
	}
	hash, err := library.FilesHash(verified)
	if err != nil || hash != expectedHash {
		return PackageInfo{}, fmt.Errorf("o pacote instalado não passou na conferência")
	}
	if err = writePreference(database, personal, "package-path", target); err != nil {
		return PackageInfo{}, err
	}
	installed = true
	info := inspected.info
	info.Path, info.Managed = target, true
	return info, nil
}
