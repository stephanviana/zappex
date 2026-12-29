package desktop

import (
	"errors"
	"zappex/internal/mcpinstall"
)

func (s *Service) MCPSetup(workspace string) (mcpinstall.Setup, error) {
	s.srvMu.Lock()
	srv := s.srv
	s.srvMu.Unlock()
	if srv == nil {
		return mcpinstall.Setup{}, errors.New("Inicie a API local antes de configurar o agente.")
	}
	return mcpinstall.ManualSetup(mcpinstall.Options{Workspace: workspace, ServerURL: srv.BaseURL()})
}
