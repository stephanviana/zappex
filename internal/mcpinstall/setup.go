package mcpinstall

import (
	"encoding/json"
	"os"
	"path/filepath"

	"zappex/internal/appenv"
)

type Setup struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	JSON    string            `json:"json,omitempty"`
}

// ManualSetup produces an entry without modifying a client's configuration.
func ManualSetup(opts Options) (Setup, error) {
	command, err := persistentExecutable(opts.CommandPath)
	if err != nil {
		return Setup{}, err
	}
	server, err := ValidateLocalServerURL(opts.ServerURL)
	if err != nil {
		return Setup{}, err
	}
	workspace := opts.Workspace
	if workspace == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Setup{}, err
		}
		workspace = filepath.Join(appenv.DataHome(home), "pedidos")
	}
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		return Setup{}, err
	}
	env := map[string]string{"ZAPPEX_API_URL": server, "ZAPPEX_AGENT_WORKSPACE": workspace}
	if err := applyBrowserEnvironment(env); err != nil {
		return Setup{}, err
	}
	entry := Setup{Command: command, Args: []string{"--mcp"}, Env: env}
	raw, err := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{"flashflow": entry}}, "", "  ")
	entry.JSON = string(raw)
	return entry, err
}
