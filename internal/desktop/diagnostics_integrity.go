package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type installationManifest struct {
	Version    string            `json:"version"`
	Payload    map[string]string `json:"payload"`
	Components map[string]struct {
		Optional bool     `json:"optional"`
		Files    []string `json:"files"`
	} `json:"components"`
}

func installationCheck(directory string) DiagnosticCheck {
	result := DiagnosticCheck{ID: "installation", Label: "Integridade da instalação", State: "info", Summary: "Manifesto não disponível", Detail: "Executáveis avulsos e builds de desenvolvimento podem não ter manifesto."}
	file, err := os.Open(filepath.Join(directory, "install-manifest.json"))
	if os.IsNotExist(err) {
		return result
	}
	if err != nil {
		result.State = "warning"
		result.Summary = "Não foi possível ler o manifesto"
		return result
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 131073))
	var manifest installationManifest
	if err != nil || len(raw) > 131072 || json.Unmarshal(raw, &manifest) != nil || len(manifest.Payload) == 0 || len(manifest.Payload) > 256 {
		result.State = "error"
		result.Summary = "Manifesto inválido"
		result.Detail = "Reinstale o aplicativo com um instalador íntegro, preservando seus dados."
		return result
	}
	optional := map[string]bool{}
	for _, component := range manifest.Components {
		if component.Optional {
			for _, path := range component.Files {
				optional[path] = true
			}
		}
	}
	// Earlier installers represented Creative Rules only through their paths.
	if len(manifest.Components) == 0 {
		for path := range manifest.Payload {
			if strings.HasPrefix(path, "creative-rules/") {
				optional[path] = true
			}
		}
	}
	optionalPresent := false
	optionalArchive := false
	for path := range optional {
		if strings.HasSuffix(path, ".zip") {
			optionalArchive = true
		}
	}
	names := make([]string, 0, len(manifest.Payload))
	for path := range manifest.Payload {
		normalized := filepath.FromSlash(path)
		if filepath.IsAbs(normalized) || strings.Contains(path, "\\") || strings.Contains(path, ":") || filepath.Clean(normalized) != normalized || normalized == ".." || strings.HasPrefix(normalized, ".."+string(filepath.Separator)) {
			result.State = "error"
			result.Summary = "Caminhos inválidos no manifesto"
			return result
		}
		names = append(names, path)
		if optional[path] && (!optionalArchive || strings.HasSuffix(path, ".zip")) {
			if _, err := os.Lstat(filepath.Join(directory, normalized)); !os.IsNotExist(err) {
				optionalPresent = true
			}
		}
	}
	sort.Strings(names)
	for _, path := range names {
		if optional[path] && !optionalPresent {
			continue
		}
		digest, err := hex.DecodeString(manifest.Payload[path])
		if err != nil || len(digest) != sha256.Size {
			result.State = "error"
			result.Summary = "Hashes inválidos no manifesto"
			return result
		}
		actual, err := fileDigest(filepath.Join(directory, filepath.FromSlash(path)))
		if err != nil || actual != manifest.Payload[path] {
			result.State = "error"
			result.Summary = "Há arquivos ausentes ou modificados"
			result.Detail = "Reinstale os componentes oficiais. Preserve suas personalizações na biblioteca pessoal."
			return result
		}
	}
	result.State = "ok"
	result.Summary = "Arquivos correspondem ao manifesto"
	result.Detail = fmt.Sprintf("Versão instalada %s. Componentes opcionais ausentes são respeitados.", manifest.Version)
	return result
}

func fileDigest(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 128*1024*1024 {
		return "", fmt.Errorf("arquivo inválido")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, io.LimitReader(file, 128*1024*1024+1)); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
