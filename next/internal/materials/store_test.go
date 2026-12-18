package materials

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/db"
)

func pngFixture() []byte {
	return []byte{137, 80, 78, 71, 13, 10, 26, 10, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
}

func mp4Fixture() []byte {
	header := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}
	return append(header, []byte("mdatpayload")...)
}

func TestImportDeduplicatesBySHA256AndPreservesFile(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.sqlite")
	matDir := filepath.Join(root, "materials")
	database, err := db.OpenReadWrite(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	first, err := Import(context.Background(), database, matDir, bytes.NewReader(pngFixture()), "foto.png")
	if err != nil {
		t.Fatal(err)
	}
	if first.MIME != "image/png" || !first.Available {
		t.Fatalf("unexpected first material: %#v", first)
	}
	second, err := Import(context.Background(), database, matDir, bytes.NewReader(pngFixture()), "copia.png")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.SHA256 != first.SHA256 {
		t.Fatalf("expected deduplication, got %#v vs %#v", first, second)
	}
}

func TestImportRejectsSpoofedExtensionAndOversizedImage(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.sqlite")
	matDir := filepath.Join(root, "materials")
	database, err := db.OpenReadWrite(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	if _, err := Import(context.Background(), database, matDir, bytes.NewReader([]byte("not an image")), "fake.png"); err == nil {
		t.Fatal("expected invalid PNG magic bytes to fail")
	}

	oversized := append(pngFixture(), bytes.Repeat([]byte("a"), int(MaterialLimit))...)
	if _, err := Import(context.Background(), database, matDir, bytes.NewReader(oversized), "big.png"); err == nil {
		t.Fatal("expected >8MB PNG to fail")
	}
}

func TestHTTPServiceUploadAndRangeServeMP4(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "app.sqlite")
	matDir := filepath.Join(root, "materials")
	svc := NewHTTPService(dbPath, matDir)

	uploadReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(mp4Fixture()))
	uploadReq.Header.Set("Content-Type", "application/octet-stream")
	uploadReq.Header.Set("X-Flow-Filename", url.PathEscape("clonar ref.mp4"))
	uploadRes := httptest.NewRecorder()
	svc.ServeHTTP(uploadRes, uploadReq)
	if uploadRes.Code != http.StatusOK {
		t.Fatalf("upload status = %d: %s", uploadRes.Code, uploadRes.Body.String())
	}
	var mat Material
	if err := json.Unmarshal(uploadRes.Body.Bytes(), &mat); err != nil {
		t.Fatal(err)
	}
	if mat.MIME != "video/mp4" {
		t.Fatalf("expected video/mp4, got %q", mat.MIME)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/"+mat.ID, nil)
	getReq.Header.Set("Range", "bytes=0-7")
	getRes := httptest.NewRecorder()
	svc.ServeHTTP(getRes, getReq)
	if getRes.Code != http.StatusPartialContent || getRes.Body.Len() != 8 {
		t.Fatalf("expected 206 partial content (8 bytes), got %d (%d bytes)", getRes.Code, getRes.Body.Len())
	}

	// Ensure stored file exists on disk by sha256.
	if _, err := os.Stat(filepath.Join(matDir, mat.SHA256)); err != nil {
		t.Fatal(err)
	}
}
