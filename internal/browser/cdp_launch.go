package browser

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// FlowOrigin is the HTTPS origin hosting Google Flow.
	FlowOrigin = "https://flow.google.com"
	// FlowHomeURL is the initial landing URL used for dedicated Chrome sessions.
	FlowHomeURL = "https://flow.google.com/?hl=en"
	// AccountsOrigin hosts Google OAuth / login screens.
	AccountsOrigin = "https://accounts.google.com"
)

// DevToolsEndpoint describes a live Chrome remote debugging socket read from DevToolsActivePort.
type DevToolsEndpoint struct {
	Port   int    `json:"port"`
	WSPath string `json:"wsPath"`
	WSURL  string `json:"wsUrl"`
}

// ReadProfileEndpoint reads DevToolsActivePort inside profileDir when controlled Chrome is running.
func ReadProfileEndpoint(profileDir string) (DevToolsEndpoint, error) {
	raw, err := os.ReadFile(filepath.Join(profileDir, "DevToolsActivePort"))
	if err != nil {
		return DevToolsEndpoint{}, Errorf("browser_disconnected", "Navegador dedicado não está conectado ao perfil %s.", profileDir)
	}
	lines := strings.FieldsFunc(strings.TrimSpace(string(raw)), func(r rune) bool {
		return r == '\r' || r == '\n'
	})
	if len(lines) < 2 {
		return DevToolsEndpoint{}, Errorf("browser_disconnected", "DevToolsActivePort incompleto em %s.", profileDir)
	}
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port < 1 || port > 65535 {
		return DevToolsEndpoint{}, Errorf("browser_disconnected", "Porta CDP inválida em DevToolsActivePort.")
	}
	wsPath := strings.TrimSpace(lines[1])
	if !strings.HasPrefix(wsPath, "/devtools/") {
		return DevToolsEndpoint{}, Errorf("browser_disconnected", "Caminho WebSocket CDP inválido em DevToolsActivePort.")
	}
	return DevToolsEndpoint{
		Port:   port,
		WSPath: wsPath,
		WSURL:  fmt.Sprintf("ws://127.0.0.1:%d%s", port, wsPath),
	}, nil
}

// ConnectExisting attaches to an already-running dedicated Chrome instance without launching a new one.
func ConnectExisting(ctx context.Context, cfg Config) (*Client, DevToolsEndpoint, error) {
	ep, err := ReadProfileEndpoint(cfg.Profile)
	if err != nil {
		return nil, DevToolsEndpoint{}, err
	}
	client, err := DialCDP(ctx, ep.WSURL)
	if err != nil {
		return nil, DevToolsEndpoint{}, Errorf("browser_disconnected", "Chrome dedicado não respondeu ao CDP em %s: %v", ep.WSURL, err)
	}
	var version struct {
		Product string `json:"product"`
	}
	if err := client.Call(ctx, "", "Browser.getVersion", nil, &version); err != nil {
		_ = client.Close()
		return nil, DevToolsEndpoint{}, Errorf("browser_disconnected", "Sessão CDP inativa: %v", err)
	}
	return client, ep, nil
}

// ConnectOrLaunch attaches to an active controlled Chrome or launches a new controlled instance for cfg.Profile.
func ConnectOrLaunch(ctx context.Context, cfg Config) (*Client, DevToolsEndpoint, error) {
	release, err := AcquireLaunchLock(cfg.Home)
	if err != nil {
		return nil, DevToolsEndpoint{}, err
	}
	defer release()

	if open, pid := IsManualLoginOpen(cfg.Home); open {
		return nil, DevToolsEndpoint{}, Errorf("manual_login_open", "Feche a janela do Chrome aberta para login manual (PID %d) antes de conectar.", pid)
	}

	if client, ep, err := ConnectExisting(ctx, cfg); err == nil {
		return client, ep, nil
	}

	activePortFile := filepath.Join(cfg.Profile, "DevToolsActivePort")
	_ = os.Remove(activePortFile)

	exe, err := ChromeExecutable(cfg)
	if err != nil {
		return nil, DevToolsEndpoint{}, err
	}
	if err := os.MkdirAll(cfg.Profile, 0o700); err != nil {
		return nil, DevToolsEndpoint{}, err
	}
	if err := os.MkdirAll(cfg.Home, 0o700); err != nil {
		return nil, DevToolsEndpoint{}, err
	}

	args := []string{
		"--user-data-dir=" + cfg.Profile,
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-timer-throttling",
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
	}
	if runtime.GOOS == "windows" {
		args = append(args, "--disable-features=CalculateNativeWinOcclusion")
	}
	args = append(args, FlowHomeURL)

	cmd := exec.Command(exe, args...)
	cmd.Stdin = nil
	detachCommand(cmd)
	if err := cmd.Start(); err != nil {
		return nil, DevToolsEndpoint{}, Errorf("chrome_launch_failed", "Falha ao iniciar o Chrome controlado: %v", err)
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case wErr := <-exited:
			return nil, DevToolsEndpoint{}, Errorf("chrome_launch_failed", "Chrome controlado encerrou antes de publicar a porta CDP (%v).", wErr)
		case <-ctx.Done():
			return nil, DevToolsEndpoint{}, ctx.Err()
		default:
		}
		if client, ep, err := ConnectExisting(ctx, cfg); err == nil {
			return client, ep, nil
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, DevToolsEndpoint{}, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, DevToolsEndpoint{}, Errorf("chrome_launch_timeout", "Chrome não publicou DevToolsActivePort em 15s no perfil %s.", cfg.Profile)
}
