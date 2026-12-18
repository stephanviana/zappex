package flowexec

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"flow-batch-automator/desktop/internal/browser"
)

type Runtime struct {
	config func() (browser.Config, error)
	apiURL func() string
	mu     sync.Mutex
	worker *Worker
}

type WorkerStatus struct {
	Running  bool   `json:"running"`
	ClientID string `json:"clientId,omitempty"`
	Error    string `json:"error,omitempty"`
}

func NewRuntime(config func() (browser.Config, error), apiURL func() string) *Runtime {
	return &Runtime{config: config, apiURL: apiURL}
}

func (r *Runtime) WithPage(ctx context.Context, launch bool, operation func(*browser.PageSession) error) error {
	cfg, err := r.config()
	if err != nil {
		return err
	}
	release, err := browser.ReserveBrowser(cfg.Home)
	if err != nil {
		return err
	}
	defer release()
	var client *browser.Client
	if launch {
		client, _, err = browser.ConnectOrLaunch(ctx, cfg)
	} else {
		client, _, err = browser.ConnectExisting(ctx, cfg)
	}
	if err != nil {
		return err
	}
	defer client.Close()
	page, _, err := client.SelectOrOpenFlowPage(ctx, "")
	if err != nil {
		return err
	}
	return operation(page)
}

func (r *Runtime) Status(ctx context.Context) (browser.SessionSnapshot, error) {
	cfg, err := r.config()
	if err != nil {
		return browser.SessionSnapshot{}, err
	}
	if open, _ := browser.IsManualLoginOpen(cfg.Home); open {
		return browser.SessionSnapshot{State: "manual-login"}, nil
	}
	if _, err := browser.ReadProfileEndpoint(cfg.Profile); err != nil {
		return browser.SessionSnapshot{State: "browser-closed"}, nil
	}
	var snapshot browser.SessionSnapshot
	err = r.WithPage(ctx, false, func(page *browser.PageSession) error {
		var e error
		snapshot, e = browser.InspectSession(ctx, page)
		return e
	})
	if browser.IsCode(err, "browser_disconnected") {
		return browser.SessionSnapshot{State: "browser-closed"}, nil
	}
	return snapshot, err
}

func (r *Runtime) Connect(ctx context.Context) (browser.SessionSnapshot, error) {
	var snapshot browser.SessionSnapshot
	err := r.WithPage(ctx, true, func(page *browser.PageSession) error {
		var e error
		snapshot, e = browser.InspectSession(ctx, page)
		return e
	})
	return snapshot, err
}

func (r *Runtime) Login(ctx context.Context) (browser.ManualLoginResult, error) {
	cfg, err := r.config()
	if err != nil {
		return browser.ManualLoginResult{}, err
	}
	release, err := browser.ReserveBrowser(cfg.Home)
	if err != nil {
		return browser.ManualLoginResult{}, err
	}
	defer release()
	return browser.StartManualLogin(ctx, cfg)
}

func (r *Runtime) Pair(ctx context.Context) (any, error) {
	cfg, err := r.config()
	if err != nil {
		return nil, err
	}
	api, err := OpenExecutorAPI(cfg.Home, r.apiURL())
	if err != nil {
		return nil, err
	}
	return api.Pair(ctx)
}

// StartAfterPairing starts only the executor whose receipt belongs to this runtime.
func (r *Runtime) StartAfterPairing(ctx context.Context, clientID string) error {
	paired, err := r.PairedClientID()
	if err != nil {
		return err
	}
	if paired == "" || paired != clientID {
		return nil
	}
	_, err = r.Start(ctx)
	return err
}

// PairedClientID reads the saved connection without generating keys or contacting Chrome.
func (r *Runtime) PairedClientID() (string, error) {
	cfg, err := r.config()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(cfg.Home, "executor-connection.json"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var receipt storedConnection
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return "", err
	}
	if receipt.Base != strings.TrimRight(r.apiURL(), "/") {
		return "", nil
	}
	return receipt.ClientID, nil
}

func (r *Runtime) WorkerStatus() WorkerStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.worker == nil {
		return WorkerStatus{}
	}
	return r.worker.Status()
}

func (r *Runtime) Start(ctx context.Context) (WorkerStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.worker != nil && r.worker.Status().Running {
		return r.worker.Status(), nil
	}
	cfg, err := r.config()
	if err != nil {
		return WorkerStatus{}, err
	}
	api, err := OpenExecutorAPI(cfg.Home, r.apiURL())
	if err != nil {
		return WorkerStatus{}, err
	}
	if err = api.CallSigned(ctx, "GET", "/api/identity", nil, nil); err != nil {
		return WorkerStatus{}, err
	}
	release, err := browser.AcquireWorkerLock(cfg.Home)
	if err != nil {
		return WorkerStatus{}, err
	}
	worker, err := StartWorker(ctx, cfg, api, release)
	if err != nil {
		release()
		return WorkerStatus{}, err
	}
	r.worker = worker
	return worker.Status(), nil
}

func (r *Runtime) Pause(ctx context.Context) (WorkerStatus, error) {
	cfg, err := r.config()
	if err != nil {
		return WorkerStatus{}, err
	}
	api, err := OpenExecutorAPI(cfg.Home, r.apiURL())
	if err != nil {
		return WorkerStatus{}, err
	}
	err = api.CallSigned(ctx, "POST", "/api/queue/control", map[string]string{"action": "pause"}, nil)
	return r.WorkerStatus(), err
}

func (r *Runtime) Close() {
	r.mu.Lock()
	worker := r.worker
	r.mu.Unlock()
	if worker != nil {
		worker.Stop()
	}
}

func delayContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func preflightError(message string) error {
	return NewExecutionError("flow_preflight_rejected", fmt.Sprintf("%s Nenhuma geração foi enviada.", message), true, false)
}
