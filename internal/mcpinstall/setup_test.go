package mcpinstall

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestManualSetupContainsOnlyLocalStdioEntry(t *testing.T) {
	command := absExeForTest(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	setup, err := ManualSetup(Options{CommandPath: command, Workspace: workspace, ServerURL: "http://127.0.0.1:4325"})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal([]byte(setup.JSON), &decoded); err != nil {
		t.Fatal(err)
	}
	entry := decoded.Servers["flashflow"]
	if len(entry) != 3 || entry["command"] != command || setup.Env["FLASHFLOW_API_URL"] != "http://127.0.0.1:4325" || setup.Env["FLASHFLOW_AGENT_WORKSPACE"] != workspace || setup.Args[0] != "--mcp" {
		t.Fatal(setup)
	}
	if _, err := ManualSetup(Options{CommandPath: command, ServerURL: "https://external.example"}); err == nil {
		t.Fatal("nonlocal API")
	}
}
