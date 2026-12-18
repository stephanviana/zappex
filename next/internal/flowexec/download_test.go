package flowexec

import (
	"os"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/queue"
)

func TestOutputPathUsesOneVideosDirectoryAndRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	valid := queue.FlowOutput{Root: "Flow", Directory: "Videos/product--format--id", Filename: "01-Gancho.mp4"}
	path, err := resolveOutputTarget(root, &valid, "")
	if err != nil || path != filepath.Join(root, "Flow", "Videos", "product--format--id", "01-Gancho.mp4") {
		t.Fatalf("output path %s %v", path, err)
	}
	for _, invalid := range []queue.FlowOutput{{Root: "other", Directory: valid.Directory, Filename: valid.Filename}, {Root: "Flow", Directory: "Videos/../../outside", Filename: valid.Filename}, {Root: "Flow", Directory: valid.Directory, Filename: "../overwrite.mp4"}, {Root: "Flow", Directory: valid.Directory, Filename: "wrong.txt"}, {Root: "Flow", Directory: "Videos\\..\\outside", Filename: valid.Filename}} {
		if _, err = resolveOutputTarget(root, &invalid, ""); err == nil {
			t.Fatalf("invalid output accepted %#v", invalid)
		}
	}
}

func TestMP4CopyDoesNotOverwriteExistingResult(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "source")
	dst := filepath.Join(root, "target.mp4")
	raw := []byte{0, 0, 0, 12, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	if err := os.WriteFile(src, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyAndCopyMP4(src, dst, int64(len(raw))); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyAndCopyMP4(src, dst, int64(len(raw))); err == nil {
		t.Fatal("existing result overwritten")
	}
	after, _ := os.ReadFile(dst)
	if string(after) != string(raw) {
		t.Fatal("result changed")
	}
}
