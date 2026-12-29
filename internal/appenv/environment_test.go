package appenv

import (
	"os"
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
