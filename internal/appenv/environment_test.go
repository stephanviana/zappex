package appenv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvironmentPriorityAndLegacyCompatibility(t *testing.T) {
	const current = "ZAPPEX_TEST_IDENTITY"
	const legacy = "FLASHFLOW_TEST_IDENTITY"
	t.Setenv(current, "initial")
	t.Setenv(legacy, "old")
	if err := os.Unsetenv(current); err != nil {
		t.Fatal(err)
	}
	if value := Get(current); value != "old" {
		t.Fatalf("legacy value not read: %q", value)
	}
	t.Setenv(current, "new")
	if value := Get(current); value != "new" {
		t.Fatalf("new name must take priority: %q", value)
	}
	t.Setenv(current, "")
	if value := Get(current); value != "" {
		t.Fatalf("explicit empty override ignored: %q", value)
	}
}

func TestDataHomeDoesNotInitializeFolders(t *testing.T) {
	t.Setenv("ZAPPEX_HOME", "")
	home := t.TempDir()
	want := filepath.Join(home, ".zappex")
	if got := DataHome(home); got != want {
		t.Fatalf("default home: %q", got)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("path lookup created data: %v", err)
	}
	t.Setenv("ZAPPEX_HOME", filepath.Join(home, "custom"))
	if got := DataHome(home); got != filepath.Join(home, "custom") {
		t.Fatalf("configured home: %q", got)
	}
}
