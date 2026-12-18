package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/google/uuid"
)

// ReplaceOrderImageModel preserves the original inputs and creates linked replacements.
func ReplaceOrderImageModel(ctx context.Context, dbPath, orderID string, req ModelReplacementRequest, now int64) (ModelReplacementResult, error) {
	if !req.UserAuthorized {
		return ModelReplacementResult{}, security.Forbidden("Substituição exige autorização explícita.")
	}
	if uuid.Validate(req.RequestID) != nil || !isSupportedImageModel(req.ImageModel) {
		return ModelReplacementResult{}, security.BadRequest("Modelo ou requestId inválido.")
	}
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		return ModelReplacementResult{}, err
	}
	defer database.Close()
	order, err := Get(ctx, dbPath, orderID)
	if err != nil {
		return ModelReplacementResult{}, err
	}
	if order.PreparationHash == nil || *order.PreparationHash != req.PreparationHash {
		return ModelReplacementResult{}, security.Conflict("Hash da preparação divergente.")
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return ModelReplacementResult{}, err
	}
	defer tx.Rollback()
	var previous, previousOrder, previousModel, previousHash string
	err = tx.QueryRowContext(ctx, "SELECT result,order_id,image_model,preparation_hash FROM order_model_replacements WHERE id=?", req.RequestID).Scan(&previous, &previousOrder, &previousModel, &previousHash)
	if err == nil {
		if previousOrder != order.ID || previousModel != req.ImageModel || previousHash != req.PreparationHash {
			return ModelReplacementResult{}, security.Conflict("requestId já usado com outro conteúdo.")
		}
		var result ModelReplacementResult
		if err := json.Unmarshal([]byte(previous), &result); err != nil {
			return result, err
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ModelReplacementResult{}, err
	}
	var ready int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM production_orders WHERE id=? AND state='dispatched' AND archived_at IS NULL AND preparation_hash=?`, order.ID, req.PreparationHash).Scan(&ready); err != nil {
		return ModelReplacementResult{}, err
	}
	if ready != 1 {
		return ModelReplacementResult{}, security.Conflict("Pedido precisa estar despachado e ativo.")
	}
	type dispatch struct {
		id, batch, client, body, hash, state string
		started                              bool
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.dispatch_id,d.batch_id,c.client_id,c.body,c.body_hash,c.state,
 EXISTS(SELECT 1 FROM flow_batches b WHERE b.id=d.batch_id AND b.status<>'draft')
 FROM order_dispatches d JOIN dispatch_current_commands c ON c.id=d.dispatch_id WHERE d.order_id=?
 AND NOT EXISTS(SELECT 1 FROM dispatch_closures x WHERE x.dispatch_id=d.dispatch_id)`, order.ID)
	if err != nil {
		return ModelReplacementResult{}, err
	}
	var dispatches []dispatch
	for rows.Next() {
		var d dispatch
		if err := rows.Scan(&d.id, &d.batch, &d.client, &d.body, &d.hash, &d.state, &d.started); err != nil {
			rows.Close()
			return ModelReplacementResult{}, err
		}
		dispatches = append(dispatches, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ModelReplacementResult{}, err
	}
	rows.Close()
	if len(dispatches) == 0 {
		return ModelReplacementResult{}, security.Conflict("Nenhum grupo aberto para substituição.")
	}
	for _, d := range dispatches {
		var running, authorized int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM queue_controls WHERE client_id=? AND running=1", d.client).Scan(&running); err != nil {
			return ModelReplacementResult{}, err
		}
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM clients WHERE id=? AND authorized_at IS NOT NULL AND revoked_at IS NULL", d.client).Scan(&authorized); err != nil {
			return ModelReplacementResult{}, err
		}
		if running > 0 || authorized != 1 {
			return ModelReplacementResult{}, security.Conflict("Pause a fila e confira a autorização do executor.")
		}
	}
	result := ModelReplacementResult{ID: req.RequestID, OrderID: order.ID, ImageModel: req.ImageModel}
	if _, err = tx.ExecContext(ctx, "INSERT INTO order_model_replacements(id,order_id,client_id,preparation_hash,image_model,authorized_at,result) VALUES(?,?,?,?,?,?,'{}')", req.RequestID, order.ID, dispatches[0].client, req.PreparationHash, req.ImageModel, now); err != nil {
		return result, err
	}
	for _, d := range dispatches {
		count, err := replaceModelTasks(ctx, tx, d.batch, req.RequestID, req.ImageModel, now)
		if err != nil {
			return result, err
		}
		result.Updated += count
		if d.started {
			if count == 0 || d.state != "queued" {
				return result, security.Conflict("Projeto iniciado sem takes substituíveis.")
			}
			continue
		}
		var cmd batches.DispatchCommand
		if err := json.Unmarshal([]byte(d.body), &cmd); err != nil {
			return result, err
		}
		cmd.Authorization.ApprovedAt = now
		cmd.Authorization.ExpiresAt = now + AuthTTLMs
		for i := range cmd.Manifest.Tasks {
			cmd.Manifest.Tasks[i].ImageModel = req.ImageModel
		}
		raw, err := batches.MarshalCompact(cmd)
		if err != nil {
			return result, err
		}
		hash, err := queue.HashJSON(cmd)
		if err != nil {
			return result, err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO dispatch_model_versions(dispatch_id,request_id,previous_body_hash,body,body_hash) VALUES(?,?,?,?,?)", d.id, req.RequestID, d.hash, string(raw), hash); err != nil {
			return result, err
		}
	}
	raw, err := MarshalCompactJSON(result)
	if err != nil {
		return result, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE order_model_replacements SET result=? WHERE id=?", raw, req.RequestID); err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}
func isSupportedImageModel(model string) bool {
	for _, option := range ImageModels {
		if option.ID == model {
			return true
		}
	}
	return false
}
