package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zappex/internal/paths"
)

func TestDiagnosticsDoesNotInitializeDataOrExposeRawErrors(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "untouched")
	t.Setenv("ZAPPEX_BROWSER_HOME", filepath.Join(home, "browser"))
	t.Setenv("ZAPPEX_RULES_PACKAGE", filepath.Join(root, "missing-rules"))
	service := &Service{paths: paths.DesktopPaths{RootDir: home, DatabasePath: filepath.Join(home, "data/app.sqlite"), LibraryDir: filepath.Join(home, "library"), DownloadsDir: filepath.Join(home, "downloads")}, apiErr: "PRIVATE-ERROR-SENTINEL"}
	report, err := service.Diagnostics()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Checks) < 10 {
		t.Fatal(report)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE-ERROR-SENTINEL") || strings.Contains(string(raw), root) {
		t.Fatal("diagnostics exposed private errors or paths")
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatal("diagnostics initialized storage", err)
	}
}

func TestInstallationCheckAccountsForOptionalComponentsAndModifications(t *testing.T) {
	root := t.TempDir()
	payload := []byte("synthetic executable, never run")
	if err := os.WriteFile(filepath.Join(root, "zappex.exe"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(payload)
	manifest := installationManifest{Version: "1.0.0", Payload: map[string]string{"zappex.exe": hex.EncodeToString(hash[:]), "creative-rules/base.md": strings.Repeat("a", 64)}}
	write := func() {
		t.Helper()
		raw, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(root, "install-manifest.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if check := installationCheck(root); check.State != "ok" {
		t.Fatal("absent optional package treated as missing app", check)
	}
	if err := os.MkdirAll(filepath.Join(root, "creative-rules"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "creative-rules/base.md"), []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if check := installationCheck(root); check.State != "error" {
		t.Fatal("modified optional component accepted", check)
	}
	manifest.Payload = map[string]string{"../escape": strings.Repeat("b", 64)}
	write()
	if check := installationCheck(root); check.State != "error" {
		t.Fatal("manifest traversal accepted", check)
	}
}

func TestInstallationCheckRespectsIndependentOlderPackage(t *testing.T) {
	root := t.TempDir()
	exe := []byte("test executable")
	hash := sha256.Sum256(exe)
	if err := os.WriteFile(filepath.Join(root, "zappex.exe"), exe, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "creative-rules-package.json"), []byte(`{"file":"creative-rules-old.zip"}`), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"version": "1.0.0", "payload": map[string]string{"zappex.exe": hex.EncodeToString(hash[:]), "creative-rules-package.json": strings.Repeat("a", 64), "creative-rules-new.zip": strings.Repeat("b", 64)},
		"components": map[string]any{"creativeRules": map[string]any{"optional": true, "files": []string{"creative-rules-package.json", "creative-rules-new.zip"}}},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(root, "install-manifest.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if check := installationCheck(root); check.State != "ok" {
		t.Fatal("unselected new package treated as required", check)
	}
	if err := os.WriteFile(filepath.Join(root, "creative-rules-new.zip"), []byte("modified archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if check := installationCheck(root); check.State != "error" {
		t.Fatal("modified installed archive accepted", check)
	}
}
