package creativerules

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"zappex/internal/db"
	"zappex/internal/library"
)

type FormatOrigin struct {
	SourceID       string `json:"sourceId"`
	PackageVersion string `json:"packageVersion"`
	PackageHash    string `json:"packageHash"`
	CreatedAt      int64  `json:"createdAt"`
}

func FormatOrigins(personal, databasePath string) (map[string]FormatOrigin, error) {
	origins := map[string]FormatOrigin{}
	if _, err := os.Stat(databasePath); os.IsNotExist(err) {
		return origins, nil
	} else if err != nil {
		return nil, err
	}
	database, err := db.OpenReadOnly(databasePath)
	if err != nil {
		return nil, err
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var exists int
	if err = database.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='application_metadata'").Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return origins, nil
	}
	prefix := preferenceKey(personal, "format-origin.")
	rows, err := database.QueryContext(ctx, "SELECT key,value FROM application_metadata WHERE key LIKE ? LIMIT 2048", prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err = rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		var origin FormatOrigin
		if len(value) > 4096 || json.Unmarshal([]byte(value), &origin) != nil || !strings.HasPrefix(origin.SourceID, "official/") {
			continue
		}
		origins["personal/"+strings.TrimPrefix(key, prefix)] = origin
	}
	return origins, rows.Err()
}

func recordOrigins(databasePath, personal string, origins map[string]FormatOrigin) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, databasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for id, origin := range origins {
		raw, err := json.Marshal(origin)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO application_metadata(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", preferenceKey(personal, "format-origin."+id), string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func CreatePersonalCopy(personal, databasePath, id, text, expected, sourceID string) error {
	id = strings.TrimPrefix(id, "personal/")
	if !strings.HasPrefix(sourceID, "official/") {
		return fmt.Errorf("selecione um formato oficial para personalizar")
	}
	store := Store(personal, databasePath)
	catalog, err := store.Catalog()
	if err != nil {
		return err
	}
	if _, err = catalog.FormatPath(sourceID); err != nil {
		return err
	}
	pkg, err := CurrentPackage(personal, databasePath)
	if err != nil {
		return err
	}
	if _, err = store.SaveFormat(id, text, expected, true); err != nil {
		return err
	}
	origin := FormatOrigin{SourceID: sourceID, PackageVersion: pkg.Version, PackageHash: pkg.Hash, CreatedAt: time.Now().UnixMilli()}
	if err = recordOrigins(databasePath, personal, map[string]FormatOrigin{id: origin}); err != nil {
		return fmt.Errorf("a cópia pessoal foi salva, mas sua origem não pôde ser registrada: %w", err)
	}
	return nil
}

func RecordSeedOrigins(personal, databasePath string, pkg PackageInfo, entries []library.CatalogueEntry) error {
	origins := map[string]FormatOrigin{}
	for _, entry := range entries {
		if entry.Source != "official" {
			continue
		}
		id := strings.TrimPrefix(entry.ID, "official/")
		origins[id] = FormatOrigin{SourceID: entry.ID, PackageVersion: pkg.Version, PackageHash: pkg.Hash, CreatedAt: time.Now().UnixMilli()}
	}
	if len(origins) == 0 {
		return nil
	}
	return recordOrigins(databasePath, personal, origins)
}
