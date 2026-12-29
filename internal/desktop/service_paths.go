package desktop

import (
	"os"
	"path/filepath"

	"zappex/internal/appenv"
)

// This is the default used by --mcp; a client can override its own workspace.
func agentWorkspace() string {
	if configured := appenv.Get("ZAPPEX_AGENT_WORKSPACE"); configured != "" {
		resolved, err := filepath.Abs(configured)
		if err == nil {
			return resolved
		}
		return configured
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(appenv.DataHome(home), "pedidos")
}
