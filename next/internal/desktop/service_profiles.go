package desktop

import (
	"context"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/security"
)

func (s *Service) BrowserProfiles() (browser.Config, error) { return browser.LoadConfig() }
func (s *Service) SelectBrowserProfile(name string) (browser.Config, error) {
	return s.changeBrowserProfile(name, false)
}
func (s *Service) CreateBrowserProfile(name string) (browser.Config, error) {
	return s.changeBrowserProfile(name, true)
}
func (s *Service) changeBrowserProfile(name string, create bool) (browser.Config, error) {
	cfg, err := browser.LoadConfig()
	if err != nil {
		return cfg, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return browser.ChangeProfile(ctx, cfg, name, create)
}
func (s *Service) BrowserStopWorker() error {
	status := s.flow.WorkerStatus()
	if !status.Running {
		return nil
	}
	snapshot, err := s.ExecutorQueue(status.ClientID)
	if err != nil {
		return err
	}
	if snapshot.Running {
		return security.Conflict("Pause a fila pelo chat antes de desconectar o executor.")
	}
	for _, state := range []string{"dispatching", "submitted", "generating", "download_pending", "uncertain"} {
		if snapshot.Counts[state] > 0 {
			return security.Conflict("Confira o trabalho ativo ou incerto antes de desconectar.")
		}
	}
	s.flow.Close()
	return nil
}
func (s *Service) SetBrowserExecutable(path string) (browser.Config, error) {
	cfg, err := browser.LoadConfig()
	if err != nil {
		return cfg, err
	}
	// Selecting an executable does not terminate or start a Chrome process.
	return browser.SaveBrowserExecutable(cfg, path)
}
