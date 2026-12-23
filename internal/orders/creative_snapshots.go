package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flashflow/internal/db"
	"flashflow/internal/library"
	"flashflow/internal/security"
)

// CapturedRevision also reads historical filesystem captures without modifying them.
func CapturedRevision(ctx context.Context, dbPath string, store *library.Store, id string) (library.Revision, error) {
	database, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return library.Revision{}, err
	}
	defer database.Close()
	var raw string
	err = database.QueryRowContext(ctx, "SELECT files FROM creative_snapshots WHERE revision=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) && store != nil {
		return store.Revision(id)
	}
	if err != nil {
		return library.Revision{}, err
	}
	var files map[string]string
	if err := json.Unmarshal([]byte(raw), &files); err != nil {
		return library.Revision{}, err
	}
	hash, err := library.FilesHash(files)
	if err != nil || hash != id {
		return library.Revision{}, security.Conflict("Captura criativa divergente.")
	}
	return library.Revision{Revision: id, Files: files}, nil
}

func preparationCapture(store *library.Store, order Summary) (library.Revision, error) {
	if order.PreparationMode == AgentPreparation {
		var selected []string
		for _, product := range order.ProductItems {
			for _, group := range product.Groups {
				selected = append(selected, group.Format)
			}
		}
		files, err := library.SelectedMarkdown(store.Root, selected)
		if err != nil {
			return library.Revision{}, err
		}
		hash, err := library.FilesHash(files)
		return library.Revision{Revision: hash, Files: files}, err
	}
	return library.Revision{}, security.Conflict("Pedido histórico sem preparação por cenas. Preserve o registro e cadastre um novo pedido.")
}
