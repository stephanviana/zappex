package mcpinstall

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func readRegularFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Use um arquivo regular, sem link simbólico: %s", path)
	}
	return os.ReadFile(path)
}

func ensureRegularDir(path string) error {
	clean := filepath.Clean(path)
	parent := filepath.Dir(clean)
	if parent != clean {
		if err := ensureRegularDir(parent); err != nil {
			return err
		}
	}
	info, err := os.Lstat(clean)
	if errors.Is(err, os.ErrNotExist) {
		return os.Mkdir(clean, 0o700)
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("Use uma pasta regular, sem link simbólico: %s", clean)
	}
	return nil
}

func createBackup(path string, original []byte) (string, error) {
	backupDir := filepath.Join(filepath.Dir(path), ".flashflow-backups")
	if err := ensureRegularDir(backupDir); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%d-%s.bak", time.Now().UnixMilli(), randomHex(6))
	backupPath := filepath.Join(backupDir, name)
	if err := os.WriteFile(backupPath, original, 0o600); err != nil {
		return "", err
	}
	return backupPath, nil
}

func atomicReplace(path string, contents, expectedOriginal []byte) error {
	if err := ensureRegularDir(filepath.Dir(path)); err != nil {
		return err
	}
	tmpPath := filepath.Join(filepath.Dir(path), fmt.Sprintf(".flashflow-install-%s.tmp", randomHex(8)))
	if err := os.WriteFile(tmpPath, contents, 0o600); err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmpPath) }()

	current, err := readRegularFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, expectedOriginal) {
		return fmt.Errorf("O arquivo mudou durante a instalação. Execute novamente: %s", path)
	}
	return os.Rename(tmpPath, path)
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneAnyMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
