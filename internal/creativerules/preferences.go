package creativerules

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"zappex/internal/db"
)

func preferencesKey(root string) string {
	absolute, _ := filepath.Abs(root)
	return fmt.Sprintf("library.%x.base-mode", sha256.Sum256([]byte(filepath.Clean(absolute))))
}

func readPreference(databasePath, root, property string) (string, error) {
	if _, err := os.Stat(databasePath); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	database, err := db.OpenReadOnly(databasePath)
	if err != nil {
		return "", err
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var exists int
	if err = database.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='application_metadata'").Scan(&exists); err != nil {
		return "", err
	}
	if exists == 0 {
		return "", nil
	}
	var mode string
	err = database.QueryRowContext(ctx, "SELECT value FROM application_metadata WHERE key=?", preferenceKey(root, property)).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return mode, err
}

func writePreference(databasePath, root, property, value string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, databasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	_, err = database.ExecContext(ctx, "INSERT INTO application_metadata(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", preferenceKey(root, property), value)
	return err
}

func preferenceKey(root, property string) string {
	return strings.TrimSuffix(preferencesKey(root), "base-mode") + property
}
func readBaseMode(databasePath, root string) (string, error) {
	return readPreference(databasePath, root, "base-mode")
}
func writeBaseMode(databasePath, root, mode string) error {
	return writePreference(databasePath, root, "base-mode", mode)
}
