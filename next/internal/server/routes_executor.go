package server

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/orders"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
)

func (s *Server) registerExecutorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /orders", s.handleLocalPage)
	mux.HandleFunc("GET /connect", s.handleLocalPage)
	mux.HandleFunc("GET /library", s.handleLocalPage)

	mux.HandleFunc("GET /ws", s.hub.handleWS)
	mux.HandleFunc("POST /api/pairing", s.handlePairing)
	mux.HandleFunc("POST /api/challenges", s.handleChallenge)
	mux.HandleFunc("GET /api/identity", s.handleIdentity)

	mux.HandleFunc("GET /api/batches", s.handleAPIBatchesList)
	mux.HandleFunc("POST /api/batches", s.handleAPIBatchesAction)
	mux.HandleFunc("GET /api/dispatch", s.handleAPIDispatchList)
	mux.HandleFunc("POST /api/dispatch", s.handleAPIDispatchUpdate)
	mux.HandleFunc("POST /api/materials", s.handleAPIMaterial)

	mux.HandleFunc("GET /api/queue", s.handleAPIQueueSnapshot)
	mux.HandleFunc("POST /api/queue", s.handleAPIQueueEnqueue)
	mux.HandleFunc("GET /api/queue/tasks/{taskId}", s.handleAPIQueueTaskDetail)
	mux.HandleFunc("POST /api/queue/control", s.handleAPIQueueControl)
	mux.HandleFunc("POST /api/queue/actions", s.handleAPIQueueAction)
	mux.HandleFunc("POST /api/queue/download-recovery", s.handleAPIDownloadRecovery)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"contract":        library.PreparationContract,
		"protocolVersion": security.BrowserProtocolVersion,
	})
}

func (s *Server) handleLocalPage(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Open(w, r, time.Now()); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8"><title>FlashFlow</title></head><body><h1>FlashFlow Local Boundary</h1></body></html>`))
}

func (s *Server) verifyAuthorizedAPI(w http.ResponseWriter, r *http.Request, limit int64) (security.Client, []byte, bool) {
	raw, err := readLimitedBody(w, r, limit)
	if err != nil {
		writeError(w, err)
		return security.Client{}, nil, false
	}
	client, err := s.sigs.VerifyHTTP(r.Context(), r, raw, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return security.Client{}, nil, false
	}
	extID, err := security.ExtensionIdentity(r.Header, r.Host)
	if err != nil {
		writeError(w, err)
		return security.Client{}, nil, false
	}
	authClient, err := s.clients.Authorized(r.Context(), client.ID, extID)
	if err != nil {
		writeError(w, err)
		return security.Client{}, nil, false
	}
	return authClient, raw, true
}

func (s *Server) handlePairing(w http.ResponseWriter, r *http.Request) {
	extID, err := security.ExtensionIdentity(r.Header, r.Host)
	if err != nil {
		writeError(w, err)
		return
	}
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		PublicKey security.PublicKey `json:"publicKey"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	receipt, err := s.clients.StartPairing(r.Context(), extID, body.PublicKey, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, receipt)
}

func (s *Server) handleChallenge(w http.ResponseWriter, r *http.Request) {
	extID, err := security.ExtensionIdentity(r.Header, r.Host)
	if err != nil {
		writeError(w, err)
		return
	}
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ClientID   string `json:"clientId"`
		Method     string `json:"method"`
		Target     string `json:"target"`
		BodyDigest string `json:"bodyDigest"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	ch, err := s.sigs.CreateChallenge(r.Context(), body.ClientID, extID, body.Method, r.Host, body.Target, body.BodyDigest, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (s *Server) handleIdentity(w http.ResponseWriter, r *http.Request) {
	client, _, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"clientId":   client.ID,
		"authorized": client.AuthorizedAt != nil && client.RevokedAt == nil,
		"connected":  s.hub.IsClientConnected(client.ID),
	})
}

func (s *Server) handleAPIBatchesList(w http.ResponseWriter, r *http.Request) {
	client, _, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	list, err := s.batchStore.List(r.Context(), client.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batches": list})
}

func (s *Server) handleAPIBatchesAction(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	var act batches.BatchAction
	if err := json.Unmarshal(raw, &act); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	reply, err := s.batchStore.Handle(r.Context(), client.ID, act, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

func (s *Server) handleAPIDispatchList(w http.ResponseWriter, r *http.Request) {
	client, _, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	cmds, err := s.dispatches.ListOpenForClient(r.Context(), client.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commands": cmds})
}

func (s *Server) handleAPIDispatchUpdate(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	var upd batches.DispatchUpdate
	if err := json.Unmarshal(raw, &upd); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	rec, err := s.dispatches.Update(r.Context(), client.ID, upd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleAPIMaterial(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	var body struct {
		DispatchID string `json:"dispatchId"`
		Path       string `json:"path"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	stored, err := s.dispatches.Find(r.Context(), body.DispatchID)
	if err != nil {
		writeError(w, err)
		return
	}
	if stored.ClientID != client.ID || stored.Closure != nil {
		writeError(w, security.Forbidden("Material indisponível para este executor ou despacho encerrado."))
		return
	}

	var matchedSHA string
	for _, ref := range stored.Command.References {
		if ref.Path == body.Path {
			matchedSHA = ref.SHA256
			break
		}
	}
	if matchedSHA == "" {
		writeError(w, security.NotFound("Referência não autorizada neste despacho."))
		return
	}
	mat, err := materials.ByHash(r.Context(), s.db, matchedSHA)
	if err != nil || mat == nil {
		writeError(w, security.NotFound("Arquivo de material não encontrado."))
		return
	}
	mMeta, file, err := materials.OpenFile(r.Context(), s.db, s.cfg.Paths.MaterialsDir, mat.ID)
	if err != nil {
		writeError(w, security.NotFound("Material indisponível em disco."))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, materials.MaterialLimit+1))
	if err != nil || int64(len(data)) > materials.MaterialLimit {
		writeError(w, security.Forbidden("Material excede limite de referência."))
		return
	}
	if orders.MaterialFilename(mMeta) != body.Path && mMeta.Name != body.Path {
		// Still emit expected reference name so flow-mcp exact SHA-256 + filename verify.
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":   body.Path,
		"mime":   mMeta.MIME,
		"base64": base64.StdEncoding.EncodeToString(data),
	})
}

func (s *Server) handleAPIQueueSnapshot(w http.ResponseWriter, r *http.Request) {
	client, _, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	snap, err := s.queueRepo.Snapshot(r.Context(), client.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleAPIQueueEnqueue(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, queueBodyLimit())
	if !ok {
		return
	}
	var req struct {
		RequestID string            `json:"requestId"`
		Tasks     []queue.TaskInput `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	if err := s.validateImport(r.Context(), client.ID, req.RequestID, req.Tasks, time.Now().UnixMilli()); err != nil {
		writeError(w, err)
		return
	}
	queued, err := s.mutations.EnqueueApproved(r.Context(), client.ID, req.RequestID, req.Tasks, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	snap, err := s.queueRepo.Snapshot(r.Context(), client.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"queued":   queued,
		"snapshot": snap,
	})
}

func (s *Server) handleAPIQueueTaskDetail(w http.ResponseWriter, r *http.Request) {
	client, _, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	taskID := r.PathValue("taskId")
	task, err := s.queueDB.GetTask(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	if task.ClientID != client.ID {
		writeError(w, security.Forbidden("Take pertence a outro executor."))
		return
	}
	detail, err := s.queueRepo.Detail(r.Context(), taskID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleAPIQueueControl(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	// An authenticated pause is persistent. An executor may never clear an operator pause.
	running, err := s.mutations.Control(r.Context(), client.ID, body.Action, body.Action == "pause")
	if err != nil {
		writeError(w, err)
		return
	}
	if running {
		s.engine.Wake()
	}
	snap, err := s.queueRepo.Snapshot(r.Context(), client.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleAPIQueueAction(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	var act queue.QueueActionRequest
	if err := json.Unmarshal(raw, &act); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	task, err := s.mutations.Action(r.Context(), client.ID, act, time.Now().UnixMilli(), "extension", act.ExpectedImageGenerations)
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleAPIDownloadRecovery(w http.ResponseWriter, r *http.Request) {
	client, raw, ok := s.verifyAuthorizedAPI(w, r, MaxStandardBodyBytes)
	if !ok {
		return
	}
	if client.ExtensionID != security.BrowserExecutorID {
		writeError(w, security.Forbidden("A recuperação exige o executor nativo."))
		return
	}
	var act queue.DownloadRecoveryAction
	if err := json.Unmarshal(raw, &act); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	rec, err := s.recoveries.Action(r.Context(), client.ID, act, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, rec)
}

func queueBodyLimit() int64 {
	return 65_536
}
