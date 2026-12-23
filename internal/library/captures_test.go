package library

import "testing"

func TestFilesHashMatchesNodeJSONStringify(t *testing.T) {
	got, err := FilesHash(map[string]string{"base.md": "<!-- flow-base:1 -->"})
	if err != nil {
		t.Fatal(err)
	}
	want := "87734e022d22341dc8c0007c91da8e997bf9a0f247e6c8720e806dfa77058853"
	if got != want {
		t.Fatalf("hash mismatch: got %s, want %s", got, want)
	}
}
