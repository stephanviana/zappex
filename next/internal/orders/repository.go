package orders

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"github.com/google/uuid"
)

const currentQueueTaskClause = `NOT EXISTS (SELECT 1 FROM queue_task_substitutions replacement WHERE replacement.original_task_id=q.id)`

// List opens the existing database read-only. It never creates or migrates it.
func List(ctx context.Context, path string) (Snapshot, error) {
	snapshot := Snapshot{Orders: []Summary{}}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return snapshot, nil
	} else if err != nil {
		return snapshot, fmt.Errorf("não foi possível consultar o banco local")
	}
	database, err := db.OpenReadOnly(path)
	if err != nil {
		return snapshot, err
	}
	defer database.Close()
	snapshot.DatabaseExists = true
	snapshot.Orders, err = readOrders(ctx, database)
	return snapshot, err
}

func Get(ctx context.Context, path, idOrNumber string) (Summary, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Summary{}, fmt.Errorf("pedido não encontrado")
	}
	database, err := db.OpenReadOnly(path)
	if err != nil {
		return Summary{}, err
	}
	defer database.Close()
	return readSingleOrder(ctx, database, idOrNumber)
}

func Create(ctx context.Context, path string, rawDraft OrderDraft, catalogue []library.CatalogueEntry) (Summary, error) {
	draft, err := ValidateAndNormalizeDraft(rawDraft, catalogue)
	if err != nil {
		return Summary{}, err
	}
	bodyHash, err := ContentHash(draft)
	if err != nil {
		return Summary{}, fmt.Errorf("não foi possível calcular a assinatura do pedido")
	}
	bodyJSON, err := MarshalCompactJSON(draft)
	if err != nil {
		return Summary{}, fmt.Errorf("não foi possível serializar o pedido")
	}
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		return Summary{}, err
	}
	defer database.Close()

	if _, err := database.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return Summary{}, fmt.Errorf("não foi possível iniciar transação do pedido")
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = database.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	var existingHash string
	err = database.QueryRowContext(ctx, "SELECT body_hash FROM production_orders WHERE id=?", draft.ID).Scan(&existingHash)
	if err == nil {
		if existingHash != bodyHash {
			return Summary{}, fmt.Errorf("este pedido já foi salvo com outras configurações")
		}
		if _, err := database.ExecContext(ctx, "COMMIT"); err != nil {
			return Summary{}, fmt.Errorf("falha ao concluir consulta do pedido")
		}
		committed = true
		return readSingleOrder(ctx, database, draft.ID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Summary{}, fmt.Errorf("falha ao verificar pedido existente")
	}

	if err := verifyDraftMaterials(ctx, database, draft); err != nil {
		return Summary{}, err
	}
	cycle, err := currentOrderCycle(ctx, database)
	if err != nil {
		return Summary{}, err
	}
	publicNumber, err := nextOrderNumber(ctx, database, cycle)
	if err != nil {
		return Summary{}, err
	}
	now := time.Now().UnixMilli()
	if _, err := database.ExecContext(
		ctx,
		"INSERT INTO production_orders (id, body, body_hash, state, created_at, public_number, number_cycle) VALUES (?, ?, ?, 'awaiting-preparation', ?, ?, ?)",
		draft.ID, bodyJSON, bodyHash, now, publicNumber, cycle,
	); err != nil {
		return Summary{}, fmt.Errorf("não foi possível salvar o pedido no banco local")
	}
	for _, product := range draft.Products {
		for _, matID := range product.Materials {
			if _, err := database.ExecContext(ctx, "INSERT OR IGNORE INTO order_materials (order_id, material_id) VALUES (?, ?)", draft.ID, matID); err != nil {
				return Summary{}, fmt.Errorf("não foi possível vincular os materiais ao pedido")
			}
		}
	}
	if _, err := database.ExecContext(ctx, "COMMIT"); err != nil {
		return Summary{}, fmt.Errorf("falha ao confirmar gravação do pedido")
	}
	committed = true
	return readSingleOrder(ctx, database, draft.ID)
}

func Clear(ctx context.Context, path string, ids []string) (ClearResult, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return ClearResult{}, fmt.Errorf("selecione entre 1 e 200 pedidos para limpeza")
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return ClearResult{}, fmt.Errorf("identificador de pedido inválido")
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}

	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		return ClearResult{}, err
	}
	defer database.Close()

	if _, err := database.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return ClearResult{}, fmt.Errorf("não foi possível iniciar limpeza dos pedidos")
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = database.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	cleared := 0
	now := time.Now().UnixMilli()
	for _, id := range unique {
		order, err := readSingleOrder(ctx, database, id)
		if err != nil {
			return ClearResult{}, err
		}
		if order.ArchivedAt != nil {
			continue
		}
		if !order.Clearable {
			return ClearResult{}, fmt.Errorf("um pedido mudou ou ainda precisa de atenção. Atualize a lista antes de limpar")
		}
		if _, err := database.ExecContext(ctx, "UPDATE production_orders SET archived_at=? WHERE id=?", now, id); err != nil {
			return ClearResult{}, fmt.Errorf("falha ao arquivar pedido")
		}
		if hasTable(ctx, database, "queue_visibility") && hasTable(ctx, database, "order_dispatches") && hasTable(ctx, database, "queue_tasks") {
			if _, err := database.ExecContext(
				ctx,
				`INSERT INTO queue_visibility(task_id, revision, cleared_at)
				SELECT q.id, q.revision, ?
				FROM queue_tasks q
				WHERE EXISTS (SELECT 1 FROM order_dispatches d WHERE d.batch_id=q.batch_id AND d.order_id=?)
				  AND q.state IN ('completed','failed','cancelled')
				  AND NOT EXISTS (SELECT 1 FROM queue_visibility v WHERE v.task_id=q.id AND v.revision>=q.revision AND q.state IN ('completed','failed','cancelled'))
				ON CONFLICT(task_id) DO UPDATE SET revision=excluded.revision, cleared_at=excluded.cleared_at`,
				now, id,
			); err != nil {
				return ClearResult{}, fmt.Errorf("falha ao limpar visibilidade da fila")
			}
		}
		cleared++
	}
	if cleared > 0 {
		if err := restartEmptyOrderCycle(ctx, database); err != nil {
			return ClearResult{}, err
		}
	}
	cycle, err := currentOrderCycle(ctx, database)
	if err != nil {
		return ClearResult{}, err
	}
	nextNum, err := nextOrderNumber(ctx, database, cycle)
	if err != nil {
		return ClearResult{}, err
	}
	if _, err := database.ExecContext(ctx, "COMMIT"); err != nil {
		return ClearResult{}, fmt.Errorf("falha ao concluir limpeza")
	}
	committed = true
	return ClearResult{Cleared: cleared, NextNumber: nextNum}, nil
}

func Cancel(ctx context.Context, path, id string) (Summary, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Summary{}, fmt.Errorf("identificador de pedido inválido")
	}
	database, err := db.OpenReadWrite(ctx, path)
	if err != nil {
		return Summary{}, err
	}
	defer database.Close()

	order, err := readSingleOrder(ctx, database, id)
	if err != nil {
		return Summary{}, err
	}
	if order.State != "awaiting-preparation" && order.State != "prepared" && order.State != "cancelled" {
		return Summary{}, fmt.Errorf("o pedido está reservado ou já foi despachado. Revise a execução antes de encerrar")
	}
	if _, err := database.ExecContext(ctx, "UPDATE production_orders SET state='cancelled' WHERE id=?", id); err != nil {
		return Summary{}, fmt.Errorf("não foi possível cancelar o pedido")
	}
	return readSingleOrder(ctx, database, id)
}

func verifyDraftMaterials(ctx context.Context, database *sql.DB, draft OrderDraft) error {
	for _, product := range draft.Products {
		for _, matID := range product.Materials {
			mat, err := materials.Get(ctx, database, matID)
			if err != nil {
				return err
			}
			if !mat.Available {
				return fmt.Errorf("um material foi removido. Importe-o novamente")
			}
		}
		refMat, err := materials.Get(ctx, database, product.ReferenceID)
		if err != nil {
			return err
		}
		if !isImageMIME(refMat.MIME) {
			return fmt.Errorf("escolha uma imagem como referência de geração")
		}
		for _, group := range product.Groups {
			if group.VideoReferenceID != "" {
				vidMat, err := materials.Get(ctx, database, group.VideoReferenceID)
				if err != nil {
					return err
				}
				if vidMat.MIME != "video/mp4" {
					return fmt.Errorf("escolha um vídeo MP4 como referência da clonagem")
				}
			}
		}
	}
	return nil
}

func isImageMIME(mime string) bool {
	return len(mime) >= 6 && mime[:6] == "image/"
}

type numberReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func currentOrderCycle(ctx context.Context, database numberReader) (int, error) {
	var raw string
	if err := database.QueryRowContext(ctx, "SELECT value FROM application_metadata WHERE key='orders_cycle'").Scan(&raw); err != nil {
		return 0, fmt.Errorf("banco incompatível com a consulta de pedidos desta versão")
	}
	var cycle int
	if _, err := fmt.Sscan(raw, &cycle); err != nil {
		return 0, fmt.Errorf("ciclo de numeração inválido")
	}
	return cycle, nil
}

func nextOrderNumber(ctx context.Context, database numberReader, cycle int) (int, error) {
	var next int
	if err := database.QueryRowContext(ctx, "SELECT COALESCE(MAX(public_number),0)+1 FROM production_orders WHERE number_cycle=?", cycle).Scan(&next); err != nil {
		return 0, fmt.Errorf("falha ao calcular próximo número de pedido")
	}
	return next, nil
}

func restartEmptyOrderCycle(ctx context.Context, database *sql.DB) error {
	cycle, err := currentOrderCycle(ctx, database)
	if err != nil {
		return err
	}
	var exists int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM production_orders WHERE number_cycle=? AND archived_at IS NULL LIMIT 1", cycle).Scan(&exists); err != nil {
		return fmt.Errorf("falha ao verificar ciclo atual")
	}
	if exists == 0 {
		if _, err := database.ExecContext(ctx, "UPDATE application_metadata SET value=CAST(CAST(value AS INTEGER)+1 AS TEXT) WHERE key='orders_cycle'"); err != nil {
			return fmt.Errorf("falha ao reiniciar ciclo de numeração")
		}
	}
	return nil
}

// Preserved for unit compatibility with URI authority checks.
func sqlitePath(path string) string {
	return db.SQLitePath(path)
}
