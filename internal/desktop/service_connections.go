package desktop

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	creativerules "zappex/internal/creativerules"
	"zappex/internal/db"
	"zappex/internal/library"
	"zappex/internal/mcpinstall"
	"zappex/internal/orders"
	"zappex/internal/queue"
	"zappex/internal/security"
	"zappex/internal/server"

	"zappex/internal/appenv"
)

// ClientOverview pairs a client record with live WebSocket connection status.
type ClientOverview struct {
	security.Client
	Connected bool `json:"connected"`
}

// ConnectionOverview aggregates API server state, clients, pairing queue, and executor queue.
type ConnectionOverview struct {
	Agents          []server.MCPAgent         `json:"agents"`
	APIListening    bool                      `json:"apiListening"`
	APIBaseURL      string                    `json:"apiBaseUrl"`
	APIError        string                    `json:"apiError,omitempty"`
	Clients         []ClientOverview          `json:"clients"`
	PairingRequests []security.PairingRequest `json:"pairingRequests"`
	ActiveClientID  string                    `json:"activeClientId,omitempty"`
	Queue           *queue.QueueSnapshot      `json:"queue,omitempty"`
}

// StartLocalAPI initializes the local HTTP/WS server without aborting Wails if port or fixture blocks.
func (s *Service) StartLocalAPI() {
	s.srvMu.Lock()
	defer s.srvMu.Unlock()
	if s.srv != nil {
		return
	}

	addr := resolveAPIAddr()
	if isIncompatibleExistingFixture(s.paths.DatabasePath) {
		s.apiErr = "Banco existente sem tabela de migrações; mantendo leitura segura."
		return
	}

	srv, err := server.New(context.Background(), server.Config{
		Addr:  addr,
		Paths: s.paths,
	})
	if err != nil {
		s.apiErr = err.Error()
		return
	}
	if err := srv.Start(context.Background()); err != nil {
		_ = srv.Shutdown(context.Background())
		s.apiErr = err.Error()
		return
	}
	s.srv = srv
	s.apiErr = ""
}

// StopLocalAPI shuts down the local HTTP/WS server gracefully.
func (s *Service) StopLocalAPI() error {
	if s.flow != nil {
		s.flow.Close()
	}
	s.srvMu.Lock()
	srv := s.srv
	s.srv = nil
	s.srvMu.Unlock()
	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// ConnectionStatus returns clients, pending pairing requests, API URL, and queue summary.
func (s *Service) ConnectionStatus() (ConnectionOverview, error) {
	s.srvMu.Lock()
	srv := s.srv
	apiErr := s.apiErr
	s.srvMu.Unlock()

	overview := ConnectionOverview{
		Clients:         []ClientOverview{},
		PairingRequests: []security.PairingRequest{},
		APIError:        apiErr,
	}
	if srv != nil {
		overview.Agents = srv.MCPAgents()
		overview.APIListening = true
		overview.APIBaseURL = srv.BaseURL()
	}

	var database *sql.DB
	var shouldClose bool
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return overview, nil
		}
		return overview, nil
	}
	shouldClose = true
	if shouldClose {
		defer database.Close()
	}

	// Read-only fixture DBs without clients table return empty snapshot gracefully.
	var hasClients int
	_ = database.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='clients'`).Scan(&hasClients)
	if hasClients == 0 {
		return overview, nil
	}

	cStore := security.NewClientStore(database)
	snap, err := cStore.Status(ctx, time.Now().UnixMilli())
	if err != nil {
		return overview, err
	}
	overview.PairingRequests = snap.PairingRequests
	var singleAuthID string
	for _, c := range snap.Clients {
		conn := false
		if srv != nil {
			conn = srv.Hub().IsClientConnected(c.ID)
		}
		overview.Clients = append(overview.Clients, ClientOverview{Client: c, Connected: conn})
		if c.AuthorizedAt != nil && c.RevokedAt == nil && c.ExtensionID == security.BrowserExecutorID {
			if singleAuthID == "" {
				singleAuthID = c.ID
			}
		}
	}
	if singleAuthID != "" {
		overview.ActiveClientID = singleAuthID
		qRepo := queue.NewQueueRepository(queue.NewQueueDatabase(database))
		if qSnap, qErr := qRepo.Snapshot(ctx, singleAuthID); qErr == nil {
			overview.Queue = &qSnap
		}
	}
	return overview, nil
}

// ApprovePairing verifies code and authorizes the pending executor or extension.
func (s *Service) ApprovePairing(requestID, code string) (security.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return security.Client{}, err
	}
	defer database.Close()
	client, err := security.NewClientStore(database).ApprovePairing(ctx, requestID, code, time.Now().UnixMilli())
	if err != nil {
		return security.Client{}, err
	}
	if s.flow != nil {
		if err = s.flow.StartAfterPairing(ctx, client.ID); err != nil {
			return client, fmt.Errorf("Pareamento autorizado. O executor não conectou; use Conectar Flow para consultar e tentar novamente: %w", err)
		}
	}
	return client, nil
}

// CancelPairing cancels a pending pairing request explicitly.
func (s *Service) CancelPairing(requestID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	return security.NewClientStore(database).CancelPairing(ctx, requestID)
}

// RevokeClient revokes an authorized client and terminates any live WebSocket immediately.
func (s *Service) RevokeClient(clientID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := security.NewClientStore(database).RevokeClient(ctx, clientID, time.Now().UnixMilli()); err != nil {
		return err
	}
	s.srvMu.Lock()
	srv := s.srv
	s.srvMu.Unlock()
	if srv != nil {
		srv.Hub().RevokeClient(clientID)
	}
	return nil
}

// ExecutorQueue reads the current QueueSnapshot for a clientId.
func (s *Service) ExecutorQueue(clientID string) (queue.QueueSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return queue.QueueSnapshot{}, err
	}
	defer database.Close()
	return queue.NewQueueRepository(queue.NewQueueDatabase(database)).Snapshot(ctx, clientID)
}

// ControlQueue starts or pauses queue scheduling for clientID (operator=true).
func (s *Service) ControlQueue(clientID, action string) (queue.QueueSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadWrite(ctx, s.paths.DatabasePath)
	if err != nil {
		return queue.QueueSnapshot{}, err
	}
	defer database.Close()

	qDB := queue.NewQueueDatabase(database)
	running, err := queue.NewQueueMutations(qDB).Control(ctx, clientID, action, true)
	if err != nil {
		return queue.QueueSnapshot{}, err
	}
	s.srvMu.Lock()
	srv := s.srv
	s.srvMu.Unlock()
	if running && srv != nil {
		srv.Engine().Wake()
	}
	return queue.NewQueueRepository(qDB).Snapshot(ctx, clientID)
}

// OrderDiagnostics fetches detailed task checkpoints, failures, and MP4 paths for an order.
func (s *Service) OrderDiagnostics(idOrNumber string) (orders.OrderDiagnosticReport, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	database, err := db.OpenReadOnly(s.paths.DatabasePath)
	if err != nil {
		return orders.OrderDiagnosticReport{}, err
	}
	defer database.Close()
	return orders.OrderDiagnostic(ctx, s.paths.DatabasePath, security.NewClientStore(database), idOrNumber, time.Now().UnixMilli())
}

// InstallMCP configures the embedded Zappex MCP mode (--mcp) in Antigravity or Codex.
func (s *Service) InstallMCP(client, workspace string) (mcpinstall.Result, error) {
	s.srvMu.Lock()
	srv := s.srv
	s.srvMu.Unlock()
	if srv == nil {
		return mcpinstall.Result{}, errors.New("Inicie a API local do Zappex antes de configurar o MCP.")
	}
	return mcpinstall.Install(mcpinstall.Options{
		Client:    client,
		Workspace: workspace,
		ServerURL: srv.BaseURL(),
	})
}

// SeedCreativeRules populates an empty/new local creative library from bundled defaults.
func (s *Service) SeedCreativeRules() (library.Status, error) {
	store := creativerules.Store(s.paths.LibraryDir, s.paths.DatabasePath)
	before, err := store.GeneralRules()
	if err != nil {
		return library.Status{}, err
	}
	source, err := creativerules.PackageSource(s.paths.LibraryDir, s.paths.DatabasePath)
	if err != nil {
		return library.Status{}, err
	}
	if _, err := creativerules.SeedFromSource(s.paths.LibraryDir, source); err != nil {
		return library.Status{}, err
	}
	after, err := store.GeneralRules()
	if err != nil {
		return library.Status{}, err
	}
	if _, err = store.SaveGeneralRules(before.Mode, after.Personal, after.Hash); err != nil {
		return library.Status{}, err
	}
	catalog, err := store.Catalog()
	if err != nil {
		return library.Status{}, err
	}
	pkg, err := creativerules.CurrentPackage(s.paths.LibraryDir, s.paths.DatabasePath)
	if err != nil {
		return library.Status{}, err
	}
	entries, err := catalog.Entries()
	if err != nil {
		return library.Status{}, err
	}
	if err = creativerules.RecordSeedOrigins(s.paths.LibraryDir, s.paths.DatabasePath, pkg, entries); err != nil {
		return library.Status{}, err
	}
	return s.LibraryStatus()
}

func resolveAPIAddr() string {
	if explicit := appenv.Get("ZAPPEX_API_ADDR"); explicit != "" {
		return explicit
	}
	if port := os.Getenv("PORT"); port != "" {
		return net.JoinHostPort("127.0.0.1", port)
	}
	if os.Getenv("WAILS_SERVER_PORT") != "" {
		return "127.0.0.1:0"
	}
	return server.DefaultAddr
}

func isIncompatibleExistingFixture(dbPath string) bool {
	if dbPath == "" {
		return false
	}
	if _, err := os.Stat(dbPath); err != nil {
		return false
	}
	ro, err := db.OpenReadOnly(dbPath)
	if err != nil {
		return true
	}
	defer ro.Close()
	var tableCount, migCount int
	_ = ro.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&tableCount)
	_ = ro.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'`).Scan(&migCount)
	return tableCount > 0 && migCount == 0
}
