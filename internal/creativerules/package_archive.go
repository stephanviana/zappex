package creativerules

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"regexp"

	"zappex/internal/library"
)

const MaxPackageUpload = 16 * 1024 * 1024

var packageVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

type PackageInfo struct {
	Available   bool   `json:"available"`
	Version     string `json:"version"`
	Hash        string `json:"hash"`
	FormatCount int    `json:"formatCount"`
	Path        string `json:"path,omitempty"`
	Managed     bool   `json:"managed"`
}

type inspectedPackage struct {
	info  PackageInfo
	files map[string]string
}

func inspectArchive(raw []byte) (inspectedPackage, error) {
	if len(raw) == 0 || len(raw) > MaxPackageUpload {
		return inspectedPackage{}, fmt.Errorf("use um pacote ZIP de até 16 MB")
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return inspectedPackage{}, fmt.Errorf("o arquivo não é um ZIP válido")
	}
	if len(archive.File) > library.MaxLibraryFileCount+16 {
		return inspectedPackage{}, fmt.Errorf("o pacote excede o limite de arquivos")
	}
	var total uint64
	seen := map[string]bool{}
	for _, entry := range archive.File {
		if seen[entry.Name] || !fs.ValidPath(entry.Name) && !entry.FileInfo().IsDir() {
			return inspectedPackage{}, fmt.Errorf("o ZIP contém caminhos inválidos ou repetidos")
		}
		seen[entry.Name] = true
		if !entry.FileInfo().IsDir() && !entry.Mode().IsRegular() {
			return inspectedPackage{}, fmt.Errorf("o ZIP deve conter somente arquivos regulares")
		}
		if entry.UncompressedSize64 > uint64(library.MaxLibraryTotalSize)+65536-total {
			return inspectedPackage{}, fmt.Errorf("pacote Creative Rules excede o limite")
		}
		total += entry.UncompressedSize64
	}
	files, err := packageFSFiles(archive, true)
	if err != nil {
		return inspectedPackage{}, err
	}
	info, err := DescribePackage(archive, files)
	if err != nil {
		return inspectedPackage{}, err
	}
	return inspectedPackage{info: info, files: files}, nil
}

func DescribePackage(source fs.FS, files map[string]string) (PackageInfo, error) {
	hash, err := library.FilesHash(files)
	if err != nil {
		return PackageInfo{}, err
	}
	version := "local-" + hash[:12]
	file, err := source.Open("manifest.json")
	if err == nil {
		defer file.Close()
		raw, readErr := io.ReadAll(io.LimitReader(file, 65537))
		if readErr != nil || len(raw) > 65536 {
			return PackageInfo{}, fmt.Errorf("manifesto do pacote excede o limite")
		}
		var manifest struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(raw, &manifest) != nil || !packageVersionPattern.MatchString(manifest.Version) {
			return PackageInfo{}, fmt.Errorf("versão inválida no manifesto do pacote")
		}
		version = manifest.Version
	} else if !isMissing(err) {
		return PackageInfo{}, err
	}
	entries, err := library.MarkdownCatalogue(files)
	if err != nil {
		return PackageInfo{}, err
	}
	return PackageInfo{Available: true, Version: version, Hash: hash, FormatCount: len(entries)}, nil
}
