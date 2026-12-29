package creativerules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"zappex/internal/library"
)

var bundledArchivePattern = regexp.MustCompile(`^creative-rules-[A-Za-z0-9._+-]+\.zip$`)

// New installers ship a versioned archive and a small selection descriptor.
// Older folder distributions remain readable without moving or rewriting them.
func BundledPackageSource(directory string) (string, error) {
	pointer := filepath.Join(directory, "creative-rules-package.json")
	raw, err := library.ReadText(pointer, 2048)
	if err == nil {
		var selection struct {
			File string `json:"file"`
		}
		if json.Unmarshal([]byte(raw), &selection) != nil || !bundledArchivePattern.MatchString(selection.File) {
			return "", fmt.Errorf("descritor do pacote oficial inválido")
		}
		source := filepath.Join(directory, selection.File)
		if info, err := os.Lstat(source); err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("arquivo do pacote oficial ausente ou inválido")
		}
		return source, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	source := filepath.Join(directory, "creative-rules")
	if _, err := os.Stat(filepath.Join(source, library.BaseDocument)); os.IsNotExist(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return source, nil
}
