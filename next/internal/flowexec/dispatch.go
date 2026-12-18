package flowexec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/queue"
)

type importPlan struct {
	RequestID string            `json:"requestId"`
	Tasks     []queue.TaskInput `json:"tasks"`
}

func (w *Worker) processDispatch(ctx context.Context) error {
	var snapshot queue.QueueSnapshot
	if err := w.api.CallSigned(ctx, "GET", "/api/queue", nil, &snapshot); err != nil {
		return err
	}
	if snapshot.OperatorPaused || snapshot.BlockedByReview {
		return nil
	}
	for _, task := range snapshot.Tasks {
		switch task.State {
		case "queued", "dispatching", "submitted", "generating", "download_pending", "uncertain":
			return nil
		}
	}
	var list struct {
		Commands []batches.DispatchRecord `json:"commands"`
	}
	if err := w.api.CallSigned(ctx, "GET", "/api/dispatch", nil, &list); err != nil {
		return err
	}
	for _, record := range list.Commands {
		if record.State != "pending" {
			continue
		}
		cmd := record.Command
		if !snapshot.Running {
			if err := w.api.CallSigned(ctx, "POST", "/api/queue/control", map[string]string{"action": "start"}, nil); err != nil {
				return err
			}
		}
		err := w.dispatch(ctx, cmd)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			update := batches.DispatchUpdate{ID: cmd.ID, State: "blocked", Message: "Despacho interrompido. Confira o diagnóstico antes de outra tentativa."}
			if known, ok := AsExecutionError(err); ok {
				update.Message = known.Message
				if strings.HasPrefix(known.Code, "project_creation_") {
					update.Failure = &batches.DispatchFailure{Stage: "project-creation", Code: known.Code, Sent: !known.NotSubmitted}
				}
			}
			if updateErr := w.api.CallSigned(ctx, "POST", "/api/dispatch", update, nil); updateErr != nil {
				return updateErr
			}
			return err
		}
		return nil
	}
	return nil
}

func (w *Worker) dispatch(ctx context.Context, cmd batches.DispatchCommand) error {
	if err := batches.ValidateDispatchCommand(cmd); err != nil {
		return err
	}
	id, _ := w.api.ClientID()
	if cmd.ClientID != id || cmd.Authorization.ExpiresAt <= time.Now().UnixMilli() {
		return preflightError("A autorização do despacho expirou ou pertence a outro executor.")
	}
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", id, cmd.Manifest.ID})
	keys := map[string]string{}
	for _, take := range cmd.Manifest.Tasks {
		keys[take.ID], _ = batches.StableImportID([]string{"flow-import-v1", batchID, cmd.Manifest.ID, take.ID})
	}
	refs, err := w.dispatchMaterials(ctx, cmd, keys)
	if err != nil {
		return err
	}
	batch, err := w.prepareBatch(ctx, cmd, batchID)
	if err != nil {
		return err
	}
	plan := importPlan{RequestID: cmd.Manifest.ID, Tasks: queue.ApprovedTasks(cmd, batch, refs)}
	if err = writeImmutableJSON(filepath.Join(w.cfg.Home, "dispatch-"+cmd.ID+".json"), plan); err != nil {
		return err
	}
	if cmd.Authorization.ExpiresAt <= time.Now().UnixMilli() {
		return preflightError("Autorização expirada antes de importar os takes.")
	}
	if err = w.api.CallSigned(ctx, "POST", "/api/queue", plan, nil); err != nil {
		return err
	}
	return w.api.CallSigned(ctx, "POST", "/api/dispatch", batches.DispatchUpdate{ID: cmd.ID, State: "queued", Message: "Takes registrados no executor Go."}, nil)
}

func (w *Worker) dispatchMaterials(ctx context.Context, cmd batches.DispatchCommand, keys map[string]string) (map[string]queue.FlowReference, error) {
	found := map[string]queue.FlowReference{}
	for _, ref := range cmd.References {
		var content struct {
			Name   string `json:"name"`
			MIME   string `json:"mime"`
			Base64 string `json:"base64"`
		}
		if err := w.api.CallSigned(ctx, "POST", "/api/materials", map[string]string{"dispatchId": cmd.ID, "path": ref.Path}, &content); err != nil {
			return nil, err
		}
		raw, err := base64.StdEncoding.DecodeString(content.Base64)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(raw)
		if int64(len(raw)) != ref.Size || hex.EncodeToString(digest[:]) != ref.SHA256 || content.Name != ref.Path {
			return nil, preflightError("Material difere do despacho aprovado.")
		}
		for _, take := range cmd.Manifest.Tasks {
			if take.Reference != ref.Path {
				continue
			}
			id, _ := w.api.ClientID()
			assetID, _ := batches.StableImportID([]string{"flow-browser-reference-v1", id, keys[take.ID], ref.SHA256})
			if err = writeImmutable(filepath.Join(w.cfg.Home, "references", assetID+".bin"), raw); err != nil {
				return nil, err
			}
			found[take.ID] = queue.FlowReference{AssetID: assetID, Name: content.Name, MIME: content.MIME, Bytes: ref.Size, SHA256: ref.SHA256}
		}
	}
	if len(found) != len(cmd.Manifest.Tasks) {
		return nil, preflightError("Referência autorizada ausente.")
	}
	return found, nil
}

func (w *Worker) prepareBatch(ctx context.Context, cmd batches.DispatchCommand, id string) (batches.Batch, error) {
	release, err := browser.ReserveBrowser(w.cfg.Home)
	if err != nil {
		return batches.Batch{}, err
	}
	defer release()
	var reply batches.BatchReply
	action := func(request batches.BatchAction) error {
		return w.api.CallSigned(ctx, "POST", "/api/batches", request, &reply)
	}
	if err = action(batches.BatchAction{Action: "prepare", Draft: &batches.BatchDraft{ID: id, Name: cmd.Name, Mode: "new-project"}}); err != nil {
		return batches.Batch{}, err
	}
	if reply.Batch.Status == "ready" && reply.Batch.ProjectID != nil {
		return reply.Batch, nil
	}
	var receipt struct {
		ClientID  string `json:"clientId"`
		AttemptID string `json:"attemptId"`
		ProjectID string `json:"projectId"`
	}
	path := filepath.Join(w.cfg.Home, "project-"+id+".json")
	if raw, e := os.ReadFile(path); e == nil {
		own, _ := w.api.ClientID()
		if json.Unmarshal(raw, &receipt) != nil || receipt.ClientID != own || receipt.ProjectID == "" {
			return batches.Batch{}, preflightError("Recibo de projeto incompatível.")
		}
		err = action(batches.BatchAction{Action: "settle", ID: id, AttemptID: receipt.AttemptID, ProjectID: receipt.ProjectID, ProjectTitle: cmd.Name, Outcome: "ready"})
		return reply.Batch, err
	} else if !os.IsNotExist(e) {
		return batches.Batch{}, e
	}
	if reply.Batch.Status != "draft" {
		return batches.Batch{}, NewExecutionError("project_creation_unknown", "Criação anterior exige revisão. Nenhum projeto adicional foi criado.", false, false)
	}
	client, _, err := browser.ConnectExisting(ctx, w.cfg)
	if err != nil {
		return batches.Batch{}, err
	}
	defer client.Close()
	page, _, err := client.SelectOrOpenFlowPage(ctx, "")
	if err != nil {
		return batches.Batch{}, err
	}
	if err = action(batches.BatchAction{Action: "claim", ID: id, ExpectedRevision: &reply.Batch.Revision}); err != nil {
		return batches.Batch{}, err
	}
	if reply.AttemptID == "" {
		return batches.Batch{}, preflightError("A fila está pausada ou o projeto já foi reservado.")
	}
	attempt := reply.AttemptID
	project, creationErr := CreateProjectOnHome(ctx, page, cmd.Name)
	if creationErr != nil {
		outcome := "uncertain"
		if known, ok := AsExecutionError(creationErr); ok && known.NotSubmitted {
			outcome = "not-created"
		}
		_ = action(batches.BatchAction{Action: "settle", ID: id, AttemptID: attempt, Outcome: outcome})
		return batches.Batch{}, creationErr
	}
	receipt.ClientID, _ = w.api.ClientID()
	receipt.AttemptID = attempt
	receipt.ProjectID = project
	if err = writeImmutableJSON(path, receipt); err != nil {
		return batches.Batch{}, NewExecutionError("project_creation_unknown", "Projeto criado sem recibo local confirmado. Solicite revisão.", false, false)
	}
	err = action(batches.BatchAction{Action: "settle", ID: id, AttemptID: attempt, ProjectID: project, ProjectTitle: cmd.Name, Outcome: "ready"})
	return reply.Batch, err
}

func writeImmutableJSON(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeImmutable(path, raw)
}
func writeImmutable(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if os.IsExist(err) {
		previous, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(previous, raw) {
			return preflightError("O recibo salvo difere da entrada imutável.")
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
