package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"zappex/internal/library"
)

func TestRequireContractAcceptsOnlyZappex(t *testing.T) {
	for _, contract := range []string{library.PreparationContract, "flashflow-orders/1", "unknown/1"} {
		t.Run(contract, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/orders" {
					http.SetCookie(w, &http.Cookie{Name: "flow_session", Value: "synthetic"})
					return
				}
				if r.URL.Path != "/manage/agent/capabilities" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				_ = json.NewEncoder(w).Encode(map[string]string{"contract": contract})
			}))
			defer server.Close()
			client, err := NewAgentClient(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			err = client.RequireContract(t.Context())
			if (err == nil) != (contract == library.PreparationContract) {
				t.Fatalf("contract %q: %v", contract, err)
			}
		})
	}
}
