package flowexec

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"flow-batch-automator/desktop/internal/materials"
)

func TestReferenceAtMaterialLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "image.png", "mime": "image/png", "base64": make([]byte, materials.MaterialLimit)})
	}))
	defer server.Close()
	client := ExecutorAPI{baseURL: server.URL, httpCli: server.Client()}
	var reference struct {
		Content []byte `json:"base64"`
	}
	if err := client.rawBytes(context.Background(), "POST", "/api/materials", nil, nil, &reference); err != nil || int64(len(reference.Content)) != materials.MaterialLimit {
		t.Fatalf("material truncated: size %d, error %v", len(reference.Content), err)
	}
	if err := client.rawBytes(context.Background(), "GET", "/api/queue", nil, nil, nil); err == nil {
		t.Fatal("oversized queue response accepted")
	}
}
