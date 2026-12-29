package browser

import (
	"context"
	"strings"

	"zappex/internal/appenv"
)

// ChangeProfile only edits application-owned settings after checking native locks.
func ChangeProfile(ctx context.Context, cfg Config, name string, create bool) (Config, error) {
	if appenv.Get("ZAPPEX_BROWSER_PROFILE") != "" {
		return Config{}, Errorf("profile_environment_override", "O perfil está fixado por ZAPPEX_BROWSER_PROFILE no ambiente do aplicativo.")
	}
	name = strings.TrimSpace(name)
	if _, err := ProfileDirectory(cfg.Home, name); err != nil || name == "" {
		return Config{}, Errorf("invalid_profile", "Informe um nome válido para o perfil.")
	}
	exists := false
	for _, p := range cfg.Profiles {
		if p == name {
			exists = true
		}
	}
	if create && exists || !create && !exists {
		return Config{}, Errorf("invalid_profile", "O perfil já existe ou não está cadastrado para esta operação.")
	}
	releaseWorker, err := AcquireWorkerLock(cfg.Home)
	if err != nil {
		return Config{}, err
	}
	defer releaseWorker()
	release, err := ReserveBrowser(cfg.Home)
	if err != nil {
		return Config{}, err
	}
	defer release()
	if open, _ := IsManualLoginOpen(cfg.Home); open {
		return Config{}, Errorf("profile_busy", "Feche a janela de login antes de trocar o perfil.")
	}
	client, _, err := ConnectExisting(ctx, cfg)
	if err == nil {
		client.Close()
		return Config{}, Errorf("profile_busy", "Feche o Chrome dedicado antes de trocar o perfil.")
	}
	return SaveBrowserProfile(cfg, name)
}
