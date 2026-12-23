package browser

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type loginProcessReceipt struct {
	PID     int    `json:"pid"`
	Profile string `json:"profile"`
	At      int64  `json:"at"`
}

// ManualLoginResult reports the launched clean login Chrome process details.
type ManualLoginResult struct {
	Status  string `json:"status"`
	PID     int    `json:"pid,omitempty"`
	Profile string `json:"profile"`
	URL     string `json:"url"`
}

// IsManualLoginOpen reports whether a manual-login Chrome instance (without CDP) is active.
func IsManualLoginOpen(home string) (bool, int) {
	raw, err := os.ReadFile(filepath.Join(home, "login-process.json"))
	if err != nil {
		return false, 0
	}
	var rec loginProcessReceipt
	if json.Unmarshal(raw, &rec) != nil || rec.PID <= 0 {
		return false, 0
	}
	if IsProcessRunning(rec.PID) {
		return true, rec.PID
	}
	return false, 0
}

// StartManualLogin opens the dedicated profile in normal Chrome (no remote debugging flags) for human Google sign-in.
func StartManualLogin(ctx context.Context, cfg Config) (ManualLoginResult, error) {
	if open, pid := IsManualLoginOpen(cfg.Home); open {
		return ManualLoginResult{
			Status:  "already_open",
			PID:     pid,
			Profile: cfg.Profile,
			URL:     FlowHomeURL,
		}, nil
	}
	if _, err := ReadProfileEndpoint(cfg.Profile); err == nil {
		return ManualLoginResult{}, Errorf("manual_login_blocked", "Feche o navegador controlado aberto antes de iniciar o login manual.")
	}
	exe, err := ChromeExecutable(cfg)
	if err != nil {
		return ManualLoginResult{}, err
	}
	if err := os.MkdirAll(cfg.Profile, 0o700); err != nil {
		return ManualLoginResult{}, err
	}
	if err := os.MkdirAll(cfg.Home, 0o700); err != nil {
		return ManualLoginResult{}, err
	}

	args := []string{
		"--user-data-dir=" + cfg.Profile,
		"--no-default-browser-check",
		FlowHomeURL,
	}
	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return ManualLoginResult{}, Errorf("chrome_launch_failed", "Falha ao abrir Chrome para login manual: %v", err)
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case wErr := <-exited:
		return ManualLoginResult{}, Errorf("chrome_launch_failed", "O Chrome de login manual fechou imediatamente (%v).", wErr)
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		return ManualLoginResult{}, ctx.Err()
	case <-timer.C:
	}

	rec := loginProcessReceipt{
		PID:     cmd.Process.Pid,
		Profile: cfg.Profile,
		At:      time.Now().UnixMilli(),
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err == nil {
		_ = os.WriteFile(filepath.Join(cfg.Home, "login-process.json"), raw, 0o600)
	}
	_ = strings.TrimSpace(exe)
	return ManualLoginResult{
		Status:  "manual_login_started",
		PID:     cmd.Process.Pid,
		Profile: cfg.Profile,
		URL:     FlowHomeURL,
	}, nil
}
