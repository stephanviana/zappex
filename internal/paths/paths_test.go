package paths

import (
	"path/filepath"
	"testing"
)

func TestResolvePrecedence(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FLASHFLOW_HOME", root)
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("MATERIALS_DIR", "")
	t.Setenv("FLASHFLOW_LIBRARY_DIR", "")
	t.Setenv("LIBRARY_DIR", "")
	t.Setenv("FLASHFLOW_DOWNLOADS_DIR", filepath.Join(root, "dl"))

	resolved, err := Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if resolved.DatabasePath != filepath.Join(root, "data", "flashflow.sqlite") {
		t.Fatalf("unexpected database path %q", resolved.DatabasePath)
	}
	if resolved.MaterialsDir != filepath.Join(root, "data", "materials") {
		t.Fatalf("unexpected materials dir %q", resolved.MaterialsDir)
	}
	if resolved.LibraryDir != filepath.Join(root, "biblioteca") {
		t.Fatalf("unexpected library dir %q", resolved.LibraryDir)
	}
	if resolved.VideosDir != filepath.Join(root, "dl", "Flow", "Videos") {
		t.Fatalf("unexpected videos dir %q", resolved.VideosDir)
	}

	libFallback := filepath.Join(root, "lib-fallback")
	libPrimary := filepath.Join(root, "lib-primary")
	t.Setenv("LIBRARY_DIR", libFallback)
	resolved, err = Resolve()
	if err != nil || resolved.LibraryDir != libFallback {
		t.Fatalf("expected LIBRARY_DIR fallback, got %q (%v)", resolved.LibraryDir, err)
	}
	t.Setenv("FLASHFLOW_LIBRARY_DIR", libPrimary)
	resolved, err = Resolve()
	if err != nil || resolved.LibraryDir != libPrimary {
		t.Fatalf("expected FLASHFLOW_LIBRARY_DIR precedence, got %q (%v)", resolved.LibraryDir, err)
	}
}
