package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/db"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/paths"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
)

const (
	// DefaultAddr binds strictly to loopback matching the existing orchestrator.
	DefaultAddr = "127.0.0.1:4319"
	// MaxStandardBodyBytes caps JSON API requests at 128 KiB.
	MaxStandardBodyBytes int64 = 128 * 1024
	// MaxLibraryBodyBytes allows 12 MiB library backups and markdown saves.
	MaxLibraryBodyBytes int64 = 12 * 1024 * 1024
)

// Config configures the local orchestrator HTTP and WebSocket boundary.
type Config struct {
	Addr              string
	Paths             paths.DesktopPaths
	AgentWorkspaceDir string
}

// Server exposes the local /api/* executor routes, /manage/* management API, and /ws hub.
type Server struct {
	cfg        Config
	db         *sql.DB
	libStore   *library.Store
	clients    *security.ClientStore
	sigs       *security.SignatureService
	sessions   *security.LocalSessions
	sims       *security.SimulationStore
	batchStore *batches.BatchStore
	dispatches *batches.DispatchStore
	queueDB    *queue.QueueDatabase
	queueRepo  *queue.QueueRepository
	mutations  *queue.QueueMutations
	revisions  *queue.FlowRevisionStore
	recoveries *queue.DownloadRecoveries
	hub        *Hub
	engine     *queue.Engine

	mu         sync.Mutex
	listener   net.Listener
	httpServer *http.Server
	cancelEng  context.CancelFunc
}

// New constructs a Server wired cleanly to persistent storage without binding a socket yet.
func New(ctx context.Context, cfg Config) (*Server, error) {
	if cfg.Addr == "" {
		cfg.Addr = DefaultAddr
	}
	if cfg.Paths.DatabasePath == "" {
		resolved, err := paths.Resolve()
		if err != nil {
			return nil, err
		}
		cfg.Paths = resolved
	}
	database, err := db.OpenReadWrite(ctx, cfg.Paths.DatabasePath)
	if err != nil {
		return nil, err
	}
	libStore := &library.Store{Root: cfg.Paths.LibraryDir}

	clients := security.NewClientStore(database)
	sigs := security.NewSignatureService(database, clients)
	sessions := security.NewLocalSessions()
	sims := security.NewSimulationStore(database)
	batchStore := batches.NewBatchStore(database)
	dispatches := batches.NewDispatchStore(database)
	qDB := queue.NewQueueDatabase(database)
	qRepo := queue.NewQueueRepository(qDB)
	mutations := queue.NewQueueMutations(qDB)
	revisions := queue.NewFlowRevisionStore(qDB)
	recoveries := queue.NewDownloadRecoveries(qDB)

	s := &Server{
		cfg:        cfg,
		db:         database,
		libStore:   libStore,
		clients:    clients,
		sigs:       sigs,
		sessions:   sessions,
		sims:       sims,
		batchStore: batchStore,
		dispatches: dispatches,
		queueDB:    qDB,
		queueRepo:  qRepo,
		mutations:  mutations,
		revisions:  revisions,
		recoveries: recoveries,
	}
	s.hub = NewHub(s)
	s.engine = queue.NewEngine(qDB, s.hub)

	mux := http.NewServeMux()
	s.registerExecutorRoutes(mux)
	s.registerManageRoutes(mux)
	s.httpServer = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	return s, nil
}

// Start binds the TCP loopback listener and launches both HTTP/WS serving and the queue engine.
func (s *Server) Start(ctx context.Context) error {
	host, _, err := net.SplitHostPort(s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("endereço HTTP local inválido %q: %w", s.cfg.Addr, err)
	}
	if host != "127.0.0.1" && host != "localhost" {
		return fmt.Errorf("o servidor aceita apenas host local, não %q", host)
	}
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}

	engCtx, cancelEng := context.WithCancel(context.Background())
	s.mu.Lock()
	s.listener = ln
	s.cancelEng = cancelEng
	s.mu.Unlock()

	go s.engine.Run(engCtx)
	go func() {
		if err := s.httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cancelEng()
		}
	}()
	return nil
}

// ListenAddr returns the resolved host:port once Start has succeeded.
func (s *Server) ListenAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

// BaseURL returns the http://127.0.0.1:<port> origin for local clients and MCP connectors.
func (s *Server) BaseURL() string {
	addr := s.ListenAddr()
	if addr == "" {
		return ""
	}
	return "http://" + addr
}

// Hub exposes the WebSocket client connection hub.
func (s *Server) Hub() *Hub {
	return s.hub
}

// Engine exposes the background QueueEngine coordinator.
func (s *Server) Engine() *queue.Engine {
	return s.engine
}

// ClientStore exposes pairing/authorization queries for Wails Service bindings.
func (s *Server) ClientStore() *security.ClientStore {
	return s.clients
}

// QueueMutations exposes queue control operations for Wails Service bindings.
func (s *Server) QueueMutations() *queue.QueueMutations {
	return s.mutations
}

// Shutdown stops the queue engine, closes all WebSockets, closes HTTP server and SQLite handle.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	cancel := s.cancelEng
	httpSrv := s.httpServer
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.hub.CloseAll()
	var err error
	if httpSrv != nil {
		err = httpSrv.Shutdown(ctx)
	}
	if dbErr := s.db.Close(); err == nil {
		err = dbErr
	}
	return err
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	if r.ContentLength > limit {
		return nil, &security.CodedError{Status: http.StatusRequestEntityTooLarge, Message: "Corpo da requisição excede o limite permitido."}
	}
	reader := http.MaxBytesReader(w, r.Body, limit)
	raw, err := io.ReadAll(reader)
	if err != nil {
		if strings.Contains(err.Error(), "http: request body too large") {
			return nil, &security.CodedError{Status: http.StatusRequestEntityTooLarge, Message: "Corpo da requisição excede o limite permitido."}
		}
		return nil, security.BadRequest("Não foi possível ler o corpo da requisição.")
	}
	return raw, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	encoded, err := batches.MarshalCompact(value)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(encoded)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	msg := "Internal server error"
	var code string
	if coded, ok := security.AsCodedError(err); ok {
		status = coded.Status
		msg = coded.Message
		code = coded.Code
	}
	payload := map[string]any{"error": msg}
	if code != "" {
		payload["code"] = code
	}
	encoded, encErr := batches.MarshalCompact(payload)
	if encErr != nil {
		http.Error(w, `{"error":"Internal server error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(encoded)
}
