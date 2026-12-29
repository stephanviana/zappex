package desktop

import (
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
