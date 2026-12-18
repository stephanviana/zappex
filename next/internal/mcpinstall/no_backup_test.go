package mcpinstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDoesNotCreateUnrequestedBackup(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "mcp.json")
	original := `{"mcpServers":{"foreign":{"command":"preserve-me"}}}`
	if err := os.WriteFile(config, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Install(Options{Client: ClientAntigravity, HomeDir: root, ConfigFile: config, CommandPath: absExeForTest(t)})
	if err != nil {
		t.Fatal(err)
	}
	if result.BackupFile != "" {
		t.Fatal("unrequested backup", result.BackupFile)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "backup") || strings.Contains(entry.Name(), ".bak") {
			t.Fatal("unrequested backup", entry.Name())
		}
	}
	raw, _ := os.ReadFile(config)
	if !strings.Contains(string(raw), "preserve-me") {
		t.Fatal("unrelated server changed")
	}
}
