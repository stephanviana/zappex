package mcpinstall

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestZappexInstallPreservesLegacyEntries(t *testing.T) {
	for _, client := range []string{ClientCodex, ClientAntigravity} {
		t.Run(client, func(t *testing.T) {
			root := t.TempDir()
			codex := client == ClientCodex
			serverKey := "mcpServers"
			if codex {
				serverKey = "mcp_servers"
			}
			legacy := map[string]any{
				"command": "/old/flashflow.exe", "args": []string{"--mcp"},
				"env": map[string]string{"FLASHFLOW_API_URL": "http://127.0.0.1:4320"},
			}
			original, err := serializeConfigMap(map[string]any{
				serverKey: map[string]any{"flashflow": legacy, "foreign": map[string]any{"command": "preserve-me"}},
			}, codex)
			if err != nil {
				t.Fatal(err)
			}
			config := filepath.Join(root, "config")
			if err := os.WriteFile(config, original, 0600); err != nil {
				t.Fatal(err)
			}
			opts := Options{Client: client, HomeDir: root, ConfigFile: config, CommandPath: absExeForTest(t)}
			result, err := Install(opts)
			if err != nil || !result.Updated || result.BackupFile != "" {
				t.Fatalf("install result: %#v, %v", result, err)
			}
			raw, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := parseConfigMap(raw, codex)
			if err != nil {
				t.Fatal(err)
			}
			servers := parsed[serverKey].(map[string]any)
			before, _ := json.Marshal(legacy)
			after, _ := json.Marshal(servers["flashflow"])
			if !bytes.Equal(before, after) || servers["foreign"].(map[string]any)["command"] != "preserve-me" {
				t.Fatalf("existing entries changed: %s", raw)
			}
			entry, ok := servers["zappex"].(map[string]any)
			if !ok || entry["command"] != opts.CommandPath || len(servers) != 3 {
				t.Fatalf("missing Zappex entry: %s", raw)
			}
			result, err = Install(opts)
			if err != nil || result.Updated {
				t.Fatalf("reinstall must be idempotent: %#v, %v", result, err)
			}
		})
	}
}

func TestUnwrapNestedIdentityUsesZappexOnly(t *testing.T) {
	for _, name := range []string{"zappex", "flashflow"} {
		t.Run(name, func(t *testing.T) {
			entry := map[string]any{"command": "preserve-me"}
			servers := map[string]any{"mcpServers": map[string]any{name: entry}}
			if name == "flashflow" {
				before, _ := json.Marshal(servers)
				if err := unwrapNestedMcpServers(servers); err == nil {
					t.Fatal("legacy nested identity accepted")
				}
				after, _ := json.Marshal(servers)
				if !bytes.Equal(before, after) {
					t.Fatal("legacy configuration was mutated")
				}
				return
			}
			if err := unwrapNestedMcpServers(servers); err != nil {
				t.Fatal(err)
			}
			if len(servers) != 1 || servers[name].(map[string]any)["command"] != "preserve-me" {
				t.Fatalf("unexpected unwrapped configuration: %#v", servers)
			}
			servers["mcpServers"] = map[string]any{name: map[string]any{"command": "conflict"}}
			if err := unwrapNestedMcpServers(servers); err == nil {
				t.Fatal("must reject conflicting entries")
			}
		})
	}
}
