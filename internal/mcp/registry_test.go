package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestZappexCatalogRejectsLegacyCalls(t *testing.T) {
	srv, err := NewZappexServer("http://127.0.0.1:4319", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.onClose)
	if srv.name != "zappex" {
		t.Fatalf("unexpected server name: %s", srv.name)
	}
	names := srv.ToolNames()
	if len(names) != 46 || len(srv.tools) != len(names) {
		t.Fatalf("unexpected tools: %d advertised, %d callable", len(names), len(srv.tools))
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "zappex_") {
			t.Fatalf("unexpected tool: %s", name)
		}
		legacy := "flashflow_" + strings.TrimPrefix(name, "zappex_")
		reply := registryRequest(t, srv, "tools/call", map[string]any{"name": legacy, "arguments": map[string]any{}})
		if reply.Error == nil || reply.Error.Code != -32601 {
			t.Fatalf("legacy tool accepted: %s: %#v", legacy, reply)
		}
	}
	if len(srv.resources) != len(srv.resOrder) {
		t.Fatal("hidden resource aliases registered")
	}
	for _, uri := range srv.resOrder {
		if !strings.HasPrefix(uri, "zappex://") {
			t.Fatalf("unexpected resource: %s", uri)
		}
		legacy := "flashflow://" + strings.TrimPrefix(uri, "zappex://")
		reply := registryRequest(t, srv, "resources/read", map[string]string{"uri": legacy})
		if reply.Error == nil || reply.Error.Code != -32002 {
			t.Fatalf("legacy resource accepted: %s: %#v", legacy, reply)
		}
	}
	reply := registryRequest(t, srv, "tools/call", map[string]any{
		"name": "zappex_approve", "arguments": map[string]any{"number": 1, "userAuthorized": false},
	})
	result, ok := reply.Result.(CallResult)
	if reply.Error != nil || !ok || !result.IsError || len(result.Content) != 1 ||
		!strings.Contains(result.Content[0].Text, "userAuthorized") {
		t.Fatalf("call must reject missing authorization: %#v", reply)
	}
}

func registryRequest(t *testing.T, srv *StdioServer, method string, params any) rpcResponse {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return srv.handleRequest(context.Background(), rpcRequest{
		JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: method, Params: raw,
	})
}

func TestZappexResourceReturnsRequestedURI(t *testing.T) {
	srv := NewStdioServer("zappex", "test")
	srv.RegisterResource(ResourceDef{
		URI: "zappex://test", Name: "test",
		Read: func(context.Context) (ResourcePayload, error) {
			return ResourcePayload{URI: "zappex://test", Text: "content"}, nil
		},
	})
	reply := registryRequest(t, srv, "resources/read", map[string]string{"uri": "zappex://test"})
	if reply.Error != nil {
		t.Fatal(reply.Error)
	}
	contents := reply.Result.(map[string]any)["contents"].([]ResourcePayload)
	if len(contents) != 1 || contents[0].URI != "zappex://test" || contents[0].Text != "content" {
		t.Fatalf("unexpected resource contents: %#v", contents)
	}
}
