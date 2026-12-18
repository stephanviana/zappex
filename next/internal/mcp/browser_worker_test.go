package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/flowexec"
	"github.com/google/uuid"
)

func TestExecutorStatusFindsDesktopWorkerWithoutStartingAnother(t *testing.T) {
	home := t.TempDir()
	clientID := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/orders":
			http.SetCookie(w, &http.Cookie{Name: "flow_session", Value: "synthetic"})
		case "/manage/executor":
			if r.URL.Query().Get("clientId") != clientID {
				t.Error("status queried another identity")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"executors": []any{map[string]any{"connected": true}}})
		default:
			t.Errorf("unexpected operation %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	api, err := NewAgentClient(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	runtime := flowexec.NewRuntime(func() (browser.Config, error) { return browser.Config{Home: home}, nil }, func() string { return server.URL })
	defer runtime.Close()
	raw, _ := json.Marshal(map[string]string{"base": server.URL, "clientId": clientID})
	if err = os.WriteFile(filepath.Join(home, "executor-connection.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := connectedNativeWorker(context.Background(), api, runtime)
	if err != nil || !status.Running || status.ClientID != clientID {
		t.Fatalf("desktop worker not reflected: %#v %v", status, err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatal("status created identity, lock or browser state", entries)
	}
	if runtime.WorkerStatus().Running {
		t.Fatal("status started another worker")
	}
}
