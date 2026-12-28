package server

import (
	"github.com/google/uuid"
	"net/http"
	"testing"
	"time"
)

func TestAgentPresenceIsLiveAndOwnedBySession(t *testing.T) {
	srv, url := setupTestServer(t)
	a, b := openManageCookie(t, url), openManageCookie(t, url)
	id := uuid.NewString()
	body := map[string]any{"id": id, "name": "Agente de teste", "version": "1.2"}
	if code, _ := manageCall(t, url, a, http.MethodPost, "/manage/mcp/presence", body); code != 200 {
		t.Fatal(code)
	}
	if got := srv.MCPAgents(); len(got) != 1 || got[0].Name != "Agente de teste" {
		t.Fatal(got)
	}
	body["closed"] = true
	if code, _ := manageCall(t, url, b, http.MethodPost, "/manage/mcp/presence", body); code != 403 {
		t.Fatal("another session removed agent", code)
	}
	if code, _ := manageCall(t, url, a, http.MethodPost, "/manage/mcp/presence", body); code != 200 {
		t.Fatal(code)
	}
	if got := srv.MCPAgents(); len(got) != 0 {
		t.Fatal(got)
	}
	body["closed"] = false
	manageCall(t, url, a, http.MethodPost, "/manage/mcp/presence", body)
	srv.agents.mu.Lock()
	entry := srv.agents.entries[id]
	entry.LastSeen = time.Now().Add(-61 * time.Second).UnixMilli()
	srv.agents.entries[id] = entry
	srv.agents.mu.Unlock()
	if len(srv.MCPAgents()) != 0 {
		t.Fatal("stale agent shown as connected")
	}
}
