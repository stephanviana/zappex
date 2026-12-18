package mcpinstall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func absExeForTest(t *testing.T) string {
	t.Helper()
	name := "flashflow"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAntigravityAndCodexInstallPreservesExistingAndCreatesBackups(t *testing.T) {
	home := t.TempDir()
	cmdPath := absExeForTest(t)

	// Seed existing Antigravity config with another MCP server and extra keys.
	cfgPath := DefaultConfigFile(ClientAntigravity, home, "")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	initialJSON := `{
  "mcpServers": {
    "other-server": {
      "command": "/usr/bin/true",
      "args": []
    }
  }
}`
	if err := os.WriteFile(cfgPath, []byte(initialJSON), 0o600); err != nil {
		t.Fatalf("write initial json: %v", err)
	}

	res, err := Install(Options{BackupAuthorized: true,
		Client:      ClientAntigravity,
		HomeDir:     home,
		CommandPath: cmdPath,
	})
	if err != nil || !res.Updated || res.BackupFile == "" {
		t.Fatalf("antigravity install failed: %#v err=%v", res, err)
	}

	rawAfter, _ := os.ReadFile(cfgPath)
	var parsed map[string]any
	if err := json.Unmarshal(rawAfter, &parsed); err != nil {
		t.Fatalf("unmarshal json after: %v", err)
	}
	servers := parsed["mcpServers"].(map[string]any)
	if servers["other-server"] == nil || servers["flashflow"] == nil {
		t.Fatalf("expected both other-server and flashflow, got %#v", servers)
	}
	ffEntry := servers["flashflow"].(map[string]any)
	ffArgs, _ := ffEntry["args"].([]any)
	if len(ffArgs) != 1 || ffArgs[0] != "--mcp" {
		t.Fatalf("expected args [\"--mcp\"], got %#v", ffEntry["args"])
	}

	// Refuse overwriting a remote server URL cleanly.
	remoteCfg := filepath.Join(t.TempDir(), "remote.json")
	_ = os.WriteFile(remoteCfg, []byte(`{"mcpServers":{"flashflow":{"url":"https://example.com"}}}`), 0o600)
	if _, err := Install(Options{BackupAuthorized: true, Client: ClientAntigravity, HomeDir: home, ConfigFile: remoteCfg, CommandPath: cmdPath}); err == nil {
		t.Fatal("expected remote URL mcp_servers entry to fail safely")
	}

	// Test Codex TOML preservation & invalid TOML guard.
	codexHome := filepath.Join(home, ".codex")
	codexCfg := DefaultConfigFile(ClientCodex, home, codexHome)
	if err := os.MkdirAll(filepath.Dir(codexCfg), 0o700); err != nil {
		t.Fatalf("mkdir codex: %v", err)
	}
	initialTOML := "model = \"gpt-5\"\n\n[mcp_servers.custom]\ncommand = \"/bin/echo\"\n"
	if err := os.WriteFile(codexCfg, []byte(initialTOML), 0o600); err != nil {
		t.Fatalf("write initial toml: %v", err)
	}

	codexRes, err := Install(Options{BackupAuthorized: true,
		Client:      ClientCodex,
		HomeDir:     home,
		CodexHome:   codexHome,
		CommandPath: cmdPath,
	})
	if err != nil || !codexRes.Updated || codexRes.BackupFile == "" {
		t.Fatalf("codex install failed: %#v err=%v", codexRes, err)
	}
	afterTOML, _ := os.ReadFile(codexCfg)
	if !strings.Contains(string(afterTOML), "gpt-5") || !strings.Contains(string(afterTOML), "[mcp_servers.custom]") || !strings.Contains(string(afterTOML), "[mcp_servers.flashflow") || !strings.Contains(string(afterTOML), `"--mcp"`) {
		t.Fatalf("unexpected codex TOML output:\n%s", string(afterTOML))
	}

	badTOML := filepath.Join(t.TempDir(), "bad.toml")
	_ = os.WriteFile(badTOML, []byte("[broken = true"), 0o600)
	if _, err := Install(Options{BackupAuthorized: true, Client: ClientCodex, HomeDir: home, ConfigFile: badTOML, CommandPath: cmdPath}); err == nil {
		t.Fatal("expected malformed TOML to fail cleanly without overwriting")
	}
}

func TestPersistentMCPEntry(t *testing.T) {
	root := t.TempDir()
	codexHome := filepath.Join(root, "custom codex")
	t.Setenv("CODEX_HOME", codexHome)
	t.Setenv("FLASHFLOW_BROWSER_HOME", filepath.Join(root, "browser"))
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "profile-A")
	opts := Options{Client: ClientCodex, HomeDir: root, CommandPath: absExeForTest(t)}
	res, err := Install(opts)
	if err != nil || res.ConfigFile != filepath.Join(codexHome, "config.toml") || res.BackupFile != "" {
		t.Fatalf("config: %#v %v", res, err)
	}
	raw, err := os.ReadFile(res.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	config, err := parseConfigMap(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	entry := config["mcp_servers"].(map[string]any)["flashflow"].(map[string]any)
	env, err := readEnvMap(entry, "env")
	if err != nil || entry["command"] != opts.CommandPath || env["FLASHFLOW_BROWSER_HOME"] != os.Getenv("FLASHFLOW_BROWSER_HOME") || env["FLASHFLOW_BROWSER_PROFILE"] != "profile-A" {
		t.Fatalf("entry %#v, err %v", entry, err)
	}
	args, _ := json.Marshal(entry["args"])
	if string(args) != `["--mcp"]` {
		t.Fatalf("args: %s", args)
	}
}

func TestRejectTemporaryOrMissingExecutable(t *testing.T) {
	root := t.TempDir()
	bridge := filepath.Join(root, ".cache", "dev-session", "flashflow-1.exe")
	if err := os.MkdirAll(filepath.Dir(bridge), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bridge, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.toml")
	for _, path := range []string{bridge, filepath.Join(root, "missing"), root} {
		if _, err := Install(Options{Client: ClientCodex, ConfigFile: config, CommandPath: path}); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatal("unexpected config write")
	}
}
