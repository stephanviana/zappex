package server

import (
	"context"
	"encoding/json"
	"strings"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
)

// An authenticated worker cannot change the prompts or credit budget of an approved plan.
func (s *Server) validateImport(ctx context.Context, clientID, requestID string, tasks []queue.TaskInput, now int64) error {
	var raw, state string
	err := s.db.QueryRowContext(ctx, `SELECT d.body,d.state FROM dispatch_current_commands d
 WHERE d.client_id=? AND (d.id=? OR json_extract(d.body,'$.manifest.id')=?)
 AND NOT EXISTS(SELECT 1 FROM dispatch_closures c WHERE c.dispatch_id=d.id)`, clientID, requestID, requestID).Scan(&raw, &state)
	if err != nil {
		return security.Conflict("Importação sem manifesto autorizado.")
	}
	var cmd batches.DispatchCommand
	if json.Unmarshal([]byte(raw), &cmd) != nil || (state != "pending" && state != "queued") {
		return security.Conflict("Despacho indisponível.")
	}
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", clientID, cmd.Manifest.ID})
	var projectID string
	if err := s.db.QueryRowContext(ctx, "SELECT project_id FROM flow_batches WHERE id=? AND client_id=? AND status='ready'", batchID, clientID).Scan(&projectID); err != nil {
		return security.Conflict("Projeto ainda não confirmado.")
	}
	batch := batches.Batch{ID: batchID, ProjectID: &projectID}
	refs := map[string]queue.FlowReference{}
	for _, take := range cmd.Manifest.Tasks {
		var approved *batches.ApprovedReference
		for _, ref := range cmd.References {
			if ref.Path == take.Reference {
				copy := ref
				approved = &copy
				break
			}
		}
		if approved == nil {
			return security.Conflict("Referência não autorizada.")
		}
		mat, err := materials.ByHash(ctx, s.db, approved.SHA256)
		if err != nil || mat == nil || !mat.Available || mat.Size != approved.Size || !strings.HasPrefix(mat.MIME, "image/") {
			return security.Conflict("Material indisponível.")
		}
		key, _ := batches.StableImportID([]string{"flow-import-v1", batchID, cmd.Manifest.ID, take.ID})
		assetID, _ := batches.StableImportID([]string{"flow-browser-reference-v1", clientID, key, approved.SHA256})
		refs[take.ID] = queue.FlowReference{AssetID: assetID, Name: approved.Path, MIME: mat.MIME, Bytes: approved.Size, SHA256: approved.SHA256}
	}
	expected := queue.ApprovedTasks(cmd, batch, refs)
	expectedHash, err := queue.HashJSON(expected)
	if err != nil {
		return err
	}
	actualHash, err := queue.HashJSON(tasks)
	if err != nil {
		return err
	}
	if expectedHash != actualHash {
		return security.Conflict("A importação difere do manifesto autorizado.")
	}
	if cmd.Authorization.ExpiresAt <= now {
		var prior string
		if err := s.db.QueryRowContext(ctx, "SELECT body_hash FROM queue_requests WHERE client_id=? AND request_id=?", clientID, requestID).Scan(&prior); err != nil || prior != actualHash {
			return security.Conflict("Autorização expirada.")
		}
	}
	return nil
}
