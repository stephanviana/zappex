package orders

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"

	"zappex/internal/batches"
	"zappex/internal/library"
	"zappex/internal/security"
)

// Freeze technical inputs only. Authority, time and executor come from the approval.
type frozenPlan struct {
	OrderPublication
	Contract   string                        `json:"contract"`
	Manifests  []batches.ImportManifest      `json:"manifests"`
	References [][]batches.ApprovedReference `json:"references"`
}

const planContract = "zappex/1"

func freeze(pub OrderPublication, commands []batches.DispatchCommand) frozenPlan {
	pub.Execution = nil
	plan := frozenPlan{OrderPublication: pub, Contract: planContract}
	for _, cmd := range commands {
		plan.Manifests = append(plan.Manifests, cmd.Manifest)
		plan.References = append(plan.References, cmd.References)
	}
	return plan
}

func (p frozenPlan) commands(order Summary, client string, now int64) ([]batches.DispatchCommand, error) {
	if len(p.Manifests) == 0 || len(p.Manifests) != len(p.References) {
		return nil, security.Conflict("Plano técnico incompleto.")
	}
	var commands []batches.DispatchCommand
	for i, manifest := range p.Manifests {
		cmd, err := makeCommand(order, client, now, i+1, manifest, p.References[i])
		if err != nil {
			return nil, err
		}
		if err := batches.ValidateDispatchCommand(cmd); err != nil {
			return nil, err
		}
		commands = append(commands, cmd)
	}
	return commands, nil
}

func approvedCommands(order Summary, raw string, store *library.Store, client string, now int64) ([]batches.DispatchCommand, error) {
	var p frozenPlan
	digest := sha256.Sum256([]byte(raw))
	if order.PreparationHash == nil || *order.PreparationHash != hex.EncodeToString(digest[:]) || json.Unmarshal([]byte(raw), &p) != nil {
		return nil, security.Conflict("Preparação ausente ou divergente do hash registrado.")
	}
	if p.Contract == planContract || p.Contract == "flashflow/1" {
		return p.commands(order, client, now)
	}
	if p.Contract == "" && len(p.Manifests) > 0 {
		return historicalCommands(order, p, client, now)
	}
	if p.Contract != "" {
		return nil, security.Conflict("Contrato histórico não reconhecido. Preserve o manifesto original.")
	}
	return nil, security.Conflict("A preparação histórica não contém manifesto executável. Preserve o registro e cadastre um pedido na arquitetura atual.")
}

func dispatchTx(ctx context.Context, tx *sql.Tx, orderID, hash, clientID string, commands []batches.DispatchCommand, nowMs int64) error {
	res, err := tx.ExecContext(ctx, `UPDATE production_orders SET state='dispatched' WHERE id=? AND state='prepared' AND preparation_hash=? AND archived_at IS NULL
 AND EXISTS(SELECT 1 FROM clients WHERE id=? AND extension_id=? AND authorized_at IS NOT NULL AND revoked_at IS NULL)`, orderID, hash, clientID, security.BrowserExecutorID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return security.Conflict("Pedido ou autorização do executor mudou.")
	}
	for _, cmd := range commands {
		batchID, err := batches.StableImportID([]string{"flow-dispatch-v1", clientID, cmd.Manifest.ID})
		if err != nil {
			return err
		}
		if _, err = batches.InsertTx(ctx, tx, cmd, "pending", "Aguardando executor local.", nowMs); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO order_dispatches (order_id,dispatch_id,batch_id) VALUES (?,?,?)", orderID, cmd.ID, batchID); err != nil {
			return err
		}
	}
	return nil
}
