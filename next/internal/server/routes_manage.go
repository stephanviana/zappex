package server

import (
	"encoding/json"
	"net/http"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/orders"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
)

func (s *Server) registerManageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /manage/productions", s.withManage(s.handleProductionCreate))
	mux.HandleFunc("GET /manage/creative-context", s.withManage(s.handleCreativeContext))
	mux.HandleFunc("GET /manage/videos", s.withManage(s.handleVideosList))
	mux.HandleFunc("POST /manage/session/renew", s.handleSessionRenew)
	mux.HandleFunc("GET /manage/status", s.withManage(s.handleManageStatus))
	mux.HandleFunc("POST /manage/pairing/{requestId}/approve", s.withManage(s.handleManageApprovePairing))
	mux.HandleFunc("POST /manage/pairing/{requestId}/cancel", s.withManage(s.handleManageCancelPairing))
	mux.HandleFunc("POST /manage/clients/{clientId}/revoke", s.withManage(s.handleManageRevokeClient))

	mux.HandleFunc("GET /manage/agent/capabilities", s.withManage(s.handleCapabilities))
	mux.HandleFunc("GET /manage/models", s.withManage(s.handleModels))

	mux.HandleFunc("GET /manage/executor", s.withManage(s.handleManageExecutorStatus))
	mux.HandleFunc("POST /manage/executor/control", s.withManage(s.handleManageExecutorControl))

	mux.HandleFunc("GET /manage/library", s.withManage(s.handleLibraryStatus))
	mux.HandleFunc("POST /manage/library/file", s.withManage(s.handleLibraryReadFile))
	mux.HandleFunc("POST /manage/library/save", s.withManage(s.handleLibrarySaveFile))
	mux.HandleFunc("POST /manage/library/publish", s.withManage(s.handleLibraryPublish))
	mux.HandleFunc("GET /manage/library/export", s.withManage(s.handleLibraryExport))
	mux.HandleFunc("POST /manage/library/import", s.withManage(s.handleLibraryImport))

	mux.HandleFunc("GET /manage/materials/{materialId}", s.withManage(s.handleMaterialDownload))
	mux.HandleFunc("POST /manage/materials", s.withManage(s.handleMaterialUpload))

	mux.HandleFunc("GET /manage/takes/{taskId}/review", s.withManage(s.handleTakeReview))
	mux.HandleFunc("POST /manage/takes/{taskId}/revisions", s.withManage(s.handleTakePrepareRevision))
	mux.HandleFunc("POST /manage/takes/{taskId}/revisions/approve", s.withManage(s.handleTakeApproveRevision))
	mux.HandleFunc("POST /manage/takes/{taskId}/download-recovery", s.withManage(s.handleTakeAuthorizeRecovery))
	mux.HandleFunc("GET /manage/download-recoveries/{recoveryId}", s.withManage(s.handleDownloadRecoveryStatus))

	s.registerManageOrderRoutes(mux)
}

func (s *Server) withManage(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.sessions.Require(r, time.Now()); err != nil {
			writeError(w, err)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleSessionRenew(w http.ResponseWriter, r *http.Request) {
	if err := s.sessions.Renew(w, r, time.Now()); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleManageStatus(w http.ResponseWriter, r *http.Request) {
	snap, err := s.clients.Status(r.Context(), time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	type enrichedClient struct {
		security.Client
		Connected bool `json:"connected"`
	}
	enriched := make([]enrichedClient, 0, len(snap.Clients))
	for _, c := range snap.Clients {
		enriched = append(enriched, enrichedClient{
			Client:    c,
			Connected: s.hub.IsClientConnected(c.ID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"clients":         enriched,
		"pairingRequests": snap.PairingRequests,
	})
}

func (s *Server) handleManageApprovePairing(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	client, err := s.clients.ApprovePairing(r.Context(), r.PathValue("requestId"), body.Code, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"client": client})
}

func (s *Server) handleManageCancelPairing(w http.ResponseWriter, r *http.Request) {
	if err := s.clients.CancelPairing(r.Context(), r.PathValue("requestId")); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleManageRevokeClient(w http.ResponseWriter, r *http.Request) {
	clientID := r.PathValue("clientId")
	if err := s.clients.RevokeClient(r.Context(), clientID, time.Now().UnixMilli()); err != nil {
		writeError(w, err)
		return
	}
	s.hub.RevokeClient(clientID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"contract":        library.PreparationContract,
		"protocolVersion": security.BrowserProtocolVersion,
		"imageModels":     orders.ImageModels,
		"videoModels":     orders.VideoModels,
		"cloneModes":      orders.CloneModes,
	})
}

func (s *Server) handleModels(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"imageModels": orders.ImageModels,
		"videoModels": orders.VideoModels,
		"cloneModes":  orders.CloneModes,
	})
}

func (s *Server) handleManageExecutorStatus(w http.ResponseWriter, r *http.Request) {
	clientID := r.URL.Query().Get("clientId")
	snap, err := s.clients.Status(r.Context(), time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	var authorized []security.Client
	for _, c := range snap.Clients {
		if c.AuthorizedAt != nil && c.RevokedAt == nil && (clientID == "" || c.ID == clientID) {
			authorized = append(authorized, c)
		}
	}
	type executorSummary struct {
		Client     security.Client          `json:"client"`
		Connected  bool                     `json:"connected"`
		Queue      queue.QueueSnapshot      `json:"queue"`
		Dispatches []batches.DispatchRecord `json:"dispatches"`
	}
	executors := make([]executorSummary, 0, len(authorized))
	for _, c := range authorized {
		qSnap, err := s.queueRepo.Snapshot(r.Context(), c.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		dCmds, err := s.dispatches.ListOpenForClient(r.Context(), c.ID)
		if err != nil {
			writeError(w, err)
			return
		}
		executors = append(executors, executorSummary{
			Client:     c,
			Connected:  s.hub.IsClientConnected(c.ID),
			Queue:      qSnap,
			Dispatches: dCmds,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"executors": executors})
}

func (s *Server) handleManageExecutorControl(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Action   string `json:"action"`
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	targetID, err := s.selectClientID(r, body.ClientID)
	if err != nil {
		writeError(w, err)
		return
	}
	running, err := s.mutations.Control(r.Context(), targetID, body.Action, true)
	if err != nil {
		writeError(w, err)
		return
	}
	if running {
		s.engine.Wake()
	}
	snap, err := s.queueRepo.Snapshot(r.Context(), targetID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"clientId": targetID, "queue": snap})
}

func (s *Server) handleLibraryStatus(w http.ResponseWriter, _ *http.Request) {
	status, err := s.libStore.Status()
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleLibraryReadFile(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Path     string `json:"path"`
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	text, usedPath, err := s.libStore.ReadFile(body.Path, body.Revision)
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     usedPath,
		"revision": body.Revision,
		"text":     text,
	})
}

func (s *Server) handleLibrarySaveFile(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxLibraryBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Path              string `json:"path"`
		Text              string `json:"text"`
		ExpectedDraftHash string `json:"expectedDraftHash"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	status, err := s.libStore.SaveFile(body.Path, body.Text, body.ExpectedDraftHash)
	if err != nil {
		writeError(w, security.Conflict(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleLibraryPublish(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ExpectedDraftHash string `json:"expectedDraftHash"`
		Message           string `json:"message"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	rev, err := s.libStore.Publish(body.ExpectedDraftHash, body.Message)
	if err != nil {
		writeError(w, security.Conflict(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) handleLibraryExport(w http.ResponseWriter, _ *http.Request) {
	b, err := s.libStore.ExportBackup()
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (s *Server) handleLibraryImport(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxLibraryBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	expectedHash := r.URL.Query().Get("expectedDraftHash")
	status, err := s.libStore.ImportBackup(raw, expectedHash)
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleMaterialDownload(w http.ResponseWriter, r *http.Request) {
	matID := r.PathValue("materialId")
	mat, f, err := materials.OpenFile(r.Context(), s.db, s.cfg.Paths.MaterialsDir, matID)
	if err != nil {
		writeError(w, security.NotFound("Material não encontrado."))
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mat.MIME)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, mat.Name, time.UnixMilli(0), f)
}

func (s *Server) handleMaterialUpload(w http.ResponseWriter, r *http.Request) {
	name := r.Header.Get("x-flow-filename")
	if name == "" {
		writeError(w, security.BadRequest("Cabeçalho x-flow-filename obrigatório."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, materials.VideoMaterialLimit+1024)
	mat, err := materials.Import(r.Context(), s.db, s.cfg.Paths.MaterialsDir, r.Body, name)
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"material": mat})
}

func (s *Server) handleTakeReview(w http.ResponseWriter, r *http.Request) {
	snap, err := orders.ReviewTake(r.Context(), s.cfg.Paths.DatabasePath, s.libStore, r.PathValue("taskId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleTakePrepareRevision(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		queue.TakeRevisionSubmission
		Execution *struct {
			UserAuthorized bool `json:"userAuthorized"`
			StartQueue     bool `json:"startQueue"`
		} `json:"execution"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	approve := false
	startQueue := false
	if body.Execution != nil {
		if !body.Execution.UserAuthorized {
			writeError(w, security.Forbidden("Execução exige userAuthorized=true."))
			return
		}
		approve = true
		startQueue = body.Execution.StartQueue
	}
	rec, err := s.revisions.Prepare(r.Context(), r.PathValue("taskId"), body.TakeRevisionSubmission, approve, startQueue, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	if rec.ApprovedAt != nil {
		s.engine.Wake()
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleTakeApproveRevision(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		RevisionID     string `json:"revisionId"`
		RequestID      string `json:"requestId"`
		UserAuthorized bool   `json:"userAuthorized"`
		StartQueue     bool   `json:"startQueue"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	if !body.UserAuthorized {
		writeError(w, security.Forbidden("Aprovação exige userAuthorized=true."))
		return
	}
	rec, err := s.revisions.Approve(r.Context(), r.PathValue("taskId"), body.RevisionID, body.RequestID, body.StartQueue, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleTakeAuthorizeRecovery(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body queue.DownloadRecoveryApproval
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	rec, err := s.recoveries.Authorize(r.Context(), r.PathValue("taskId"), body, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDownloadRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	rec, err := s.recoveries.Status(r.Context(), r.PathValue("recoveryId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) selectClientID(r *http.Request, requested string) (string, error) {
	if requested != "" {
		c, err := s.clients.Authorized(r.Context(), requested, security.BrowserExecutorID)
		if err != nil {
			return "", err
		}
		return c.ID, nil
	}
	snap, err := s.clients.Status(r.Context(), time.Now().UnixMilli())
	if err != nil {
		return "", err
	}
	var eligible []security.Client
	for _, c := range snap.Clients {
		if c.AuthorizedAt != nil && c.RevokedAt == nil && c.ExtensionID == security.BrowserExecutorID {
			eligible = append(eligible, c)
		}
	}
	if len(eligible) == 1 {
		return eligible[0].ID, nil
	}
	return "", security.BadRequest("Conecte um executor autorizado ou informe clientId.")
}
