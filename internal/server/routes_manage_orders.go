package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"flashflow/internal/library"
	"flashflow/internal/orders"
	"flashflow/internal/queue"
	"flashflow/internal/security"
	"github.com/google/uuid"
)

func (s *Server) registerManageOrderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /manage/orders", s.withManage(s.handleOrdersList))
	mux.HandleFunc("POST /manage/orders", s.withManage(s.handleOrdersCreate))
	mux.HandleFunc("POST /manage/orders/clear", s.withManage(s.handleOrdersClear))

	mux.HandleFunc("GET /manage/orders/{number}", s.withManage(s.handleOrderGet))
	mux.HandleFunc("POST /manage/orders/{number}/cancel", s.withManage(s.handleOrderCancel))
	mux.HandleFunc("POST /manage/orders/{number}/claim", s.withManage(s.handleOrderClaim))
	mux.HandleFunc("POST /manage/orders/{number}/heartbeat", s.withManage(s.handleOrderHeartbeat))
	mux.HandleFunc("POST /manage/orders/{number}/context", s.withManage(s.handleOrderContext))
	mux.HandleFunc("POST /manage/orders/{number}/prepare", s.withManage(s.handleOrderPrepare))
	mux.HandleFunc("POST /manage/orders/{number}/approve", s.withManage(s.handleOrderApprove))
	mux.HandleFunc("POST /manage/orders/{number}/auto-retry", s.withManage(s.handleOrderAutoRetry))

	mux.HandleFunc("GET /manage/orders/{number}/monitor", s.withManage(s.handleOrderMonitor))
	mux.HandleFunc("GET /manage/orders/{number}/diagnostics", s.withManage(s.handleOrderDiagnostics))
	mux.HandleFunc("POST /manage/orders/{number}/diagnostics/retry", s.withManage(s.handleOrderDiagRetry))
	mux.HandleFunc("POST /manage/orders/{number}/diagnostics/resolve", s.withManage(s.handleOrderDiagResolve))
	mux.HandleFunc("POST /manage/orders/{number}/diagnostics/cancel", s.withManage(s.handleOrderDiagCancel))

	mux.HandleFunc("GET /manage/orders/{number}/dispatches/{dispatchId}/review", s.withManage(s.handleDispatchReview))
	mux.HandleFunc("POST /manage/orders/{number}/dispatches/{dispatchId}/resume", s.withManage(s.handleDispatchResume))
	mux.HandleFunc("POST /manage/orders/{number}/dispatches/{dispatchId}/close", s.withManage(s.handleDispatchClose))
	mux.HandleFunc("POST /manage/orders/{number}/image-model-replacements", s.withManage(s.handleOrderModelReplacement))
}

func (s *Server) handleOrdersList(w http.ResponseWriter, r *http.Request) {
	snap, err := orders.List(r.Context(), s.cfg.Paths.DatabasePath)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": snap.Orders})
}

func (s *Server) handleOrdersCreate(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxLibraryBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var draft orders.OrderDraft
	if err := json.Unmarshal(raw, &draft); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	files, err := library.DraftFiles(s.cfg.Paths.LibraryDir)
	if err != nil {
		writeError(w, err)
		return
	}
	cat, err := library.MarkdownCatalogue(files)
	draft.PreparationMode = orders.AgentPreparation
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	created, err := orders.Create(r.Context(), s.cfg.Paths.DatabasePath, draft, cat)
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": created})
}

func (s *Server) handleOrdersClear(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	res, err := orders.Clear(r.Context(), s.cfg.Paths.DatabasePath, body.IDs)
	if err != nil {
		writeError(w, security.BadRequest(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOrderGet(w http.ResponseWriter, r *http.Request) {
	order, err := orders.Get(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"))
	if err != nil {
		writeError(w, security.NotFound(err.Error()))
		return
	}
	plan, err := orders.PlanVariations(order)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"order":         order,
		"variationPlan": plan,
	})
}

func (s *Server) handleOrderCancel(w http.ResponseWriter, r *http.Request) {
	order, err := orders.Cancel(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"))
	if err != nil {
		writeError(w, security.Conflict(err.Error()))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": order})
}

func (s *Server) handleOrderClaim(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Worker string `json:"worker"`
		Revise bool   `json:"revise"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	res, err := orders.Claim(r.Context(), s.cfg.Paths.DatabasePath, s.libStore, r.PathValue("number"), body.Worker, body.Revise, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOrderHeartbeat(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		LeaseID string `json:"leaseId"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	order, err := orders.Heartbeat(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"), body.LeaseID, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

func (s *Server) handleOrderContext(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		LeaseID string `json:"leaseId"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	ctxData, err := orders.Context(r.Context(), s.cfg.Paths.DatabasePath, s.libStore, r.PathValue("number"), body.LeaseID, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ctxData)
}

func (s *Server) handleOrderPrepare(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxLibraryBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var pub orders.OrderPublication
	if err := json.Unmarshal(raw, &pub); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	order, err := orders.Publish(r.Context(), s.cfg.Paths.DatabasePath, s.libStore, s.clients, r.PathValue("number"), pub, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	if pub.Execution != nil {
		s.engine.Wake()
	}
	writeJSON(w, http.StatusOK, order)
}

func (s *Server) handleOrderApprove(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Approve  bool   `json:"approve"`
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	if !body.Approve {
		writeError(w, security.Forbidden("A execução exige approve=true."))
		return
	}
	clientID, err := s.selectClientID(r, body.ClientID)
	if err != nil {
		writeError(w, err)
		return
	}
	order, err := orders.Approve(r.Context(), s.cfg.Paths.DatabasePath, s.libStore, s.clients, r.PathValue("number"), clientID, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, order)
}

func (s *Server) handleOrderAutoRetry(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		RequestID string `json:"requestId"`
		Enabled   bool   `json:"enabled"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	res, err := orders.SetAutoRetry(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"), body.Enabled, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleOrderMonitor(w http.ResponseWriter, r *http.Request) {
	snap, err := orders.Monitor(r.Context(), s.cfg.Paths.DatabasePath, s.clients, s.hub.IsClientConnected, r.PathValue("number"), time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleOrderDiagnostics(w http.ResponseWriter, r *http.Request) {
	report, err := orders.OrderDiagnostic(r.Context(), s.cfg.Paths.DatabasePath, s.clients, r.PathValue("number"), time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) findOrderTaskClient(r *http.Request, orderID, taskID string) (string, error) {
	var clientID string
	err := s.db.QueryRowContext(r.Context(),
		`SELECT q.client_id FROM queue_tasks q JOIN order_dispatches d ON d.batch_id=q.batch_id
		 WHERE q.id=? AND d.order_id=?`,
		taskID, orderID,
	).Scan(&clientID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", security.NotFound("Take não encontrado neste pedido.")
	}
	if err != nil {
		return "", err
	}
	return clientID, nil
}

func (s *Server) handleOrderDiagRetry(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var act queue.QueueActionRequest
	if err := json.Unmarshal(raw, &act); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	act.Action = "retry_flow"
	order, err := orders.Get(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"))
	if err != nil {
		writeError(w, security.NotFound(err.Error()))
		return
	}
	clientID, err := s.findOrderTaskClient(r, order.ID, act.TaskID)
	if err != nil {
		writeError(w, err)
		return
	}
	task, err := s.mutations.Action(r.Context(), clientID, act, time.Now().UnixMilli(), "orders", act.ExpectedImageGenerations)
	if err != nil {
		writeError(w, err)
		return
	}
	running, _, _ := s.queueDB.ControlState(r.Context(), clientID)
	s.engine.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"task": task, "running": running})
}

func (s *Server) handleOrderDiagResolve(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		TaskID           string `json:"taskId"`
		ExpectedRevision int    `json:"expectedRevision"`
		Outcome          string `json:"outcome"`
		Note             string `json:"note"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	order, err := orders.Get(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"))
	if err != nil {
		writeError(w, security.NotFound(err.Error()))
		return
	}
	clientID, err := s.findOrderTaskClient(r, order.ID, body.TaskID)
	if err != nil {
		writeError(w, err)
		return
	}
	if body.Note == "" {
		body.Note = "Resolvido pelo operador no painel de pedidos."
	}
	task, err := s.mutations.Action(r.Context(), clientID, queue.QueueActionRequest{
		Action:           "resolve",
		RequestID:        uuid.NewString(),
		TaskID:           body.TaskID,
		ExpectedRevision: body.ExpectedRevision,
		Outcome:          body.Outcome,
		Note:             body.Note,
	}, time.Now().UnixMilli(), "orders", nil)
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleOrderDiagCancel(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		TaskID           string `json:"taskId"`
		ExpectedRevision int    `json:"expectedRevision"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	order, err := orders.Get(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"))
	if err != nil {
		writeError(w, security.NotFound(err.Error()))
		return
	}
	clientID, err := s.findOrderTaskClient(r, order.ID, body.TaskID)
	if err != nil {
		writeError(w, err)
		return
	}
	task, err := s.mutations.Action(r.Context(), clientID, queue.QueueActionRequest{
		Action:           "cancel",
		RequestID:        uuid.NewString(),
		TaskID:           body.TaskID,
		ExpectedRevision: body.ExpectedRevision,
	}, time.Now().UnixMilli(), "orders", nil)
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleDispatchReview(w http.ResponseWriter, r *http.Request) {
	rev, err := orders.ReviewDispatch(r.Context(), s.cfg.Paths.DatabasePath, s.clients, r.PathValue("number"), r.PathValue("dispatchId"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) handleDispatchResume(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		UserAuthorized  bool   `json:"userAuthorized"`
		ReviewHash      string `json:"reviewHash"`
		PreparationHash string `json:"preparationHash"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	if !body.UserAuthorized {
		writeError(w, security.Forbidden("Retomada exige userAuthorized=true."))
		return
	}
	rev, err := orders.ResumeDispatch(r.Context(), s.cfg.Paths.DatabasePath, s.clients, r.PathValue("number"), r.PathValue("dispatchId"), body.ReviewHash, body.PreparationHash, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	s.engine.Wake()
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) handleDispatchClose(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		ReviewHash      string `json:"reviewHash"`
		PreparationHash string `json:"preparationHash"`
		Note            string `json:"note"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	rev, err := orders.CloseDispatch(r.Context(), s.cfg.Paths.DatabasePath, s.clients, r.PathValue("number"), r.PathValue("dispatchId"), body.ReviewHash, body.PreparationHash, body.Note, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s *Server) handleOrderModelReplacement(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, MaxStandardBodyBytes)
	if err != nil {
		writeError(w, err)
		return
	}
	var req orders.ModelReplacementRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeError(w, security.BadRequest("Invalid JSON"))
		return
	}
	res, err := orders.ReplaceOrderImageModel(r.Context(), s.cfg.Paths.DatabasePath, r.PathValue("number"), req, time.Now().UnixMilli())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
