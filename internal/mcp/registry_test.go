package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestZappexCatalogAndLegacyAuthorization(t *testing.T) {
	srv, err := NewZappexServer("http://127.0.0.1:4319", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.onClose)
	if srv.name != "zappex" {
		t.Fatalf("unexpected server name: %s", srv.name)
	}
	names := srv.ToolNames()
	if len(names) != 46 {
		t.Fatalf("expected 46 tools, got %d", len(names))
	}
	for _, name := range names {
		if !strings.HasPrefix(name, "zappex_") {
			t.Fatalf("legacy name advertised: %s", name)
		}
		legacy := "flashflow_" + strings.TrimPrefix(name, "zappex_")
		if _, ok := srv.tools[legacy]; !ok {
			t.Fatalf("missing legacy alias: %s", legacy)
		}
	}
	for _, uri := range srv.resOrder {
		if !strings.HasPrefix(uri, "zappex://") {
			t.Fatalf("legacy resource advertised: %s", uri)
		}
	}
	for _, name := range []string{"zappex_approve", "flashflow_approve"} {
		t.Run(name, func(t *testing.T) {
			params, err := json.Marshal(map[string]any{
				"name": name, "arguments": map[string]any{"number": 1, "userAuthorized": false},
			})
			if err != nil {
				t.Fatal(err)
			}
			reply := srv.handleRequest(context.Background(), rpcRequest{
				JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/call", Params: params,
			})
			result, ok := reply.Result.(CallResult)
			if reply.Error != nil || !ok || !result.IsError || len(result.Content) != 1 ||
				!strings.Contains(result.Content[0].Text, "userAuthorized") {
				t.Fatalf("call must reject missing authorization: %#v", reply)
			}
		})
	}
}

func TestLegacyResourceReturnsRequestedURI(t *testing.T) {
	srv := NewStdioServer("zappex", "test")
	srv.RegisterResource(ResourceDef{
		URI: "zappex://test", Name: "test",
		Read: func(context.Context) (ResourcePayload, error) {
			return ResourcePayload{URI: "zappex://test", Text: "same content"}, nil
		},
	})
	registerLegacyNames(srv)
	for _, uri := range []string{"zappex://test", "flashflow://test"} {
		params, err := json.Marshal(map[string]string{"uri": uri})
		if err != nil {
			t.Fatal(err)
		}
		reply := srv.handleRequest(context.Background(), rpcRequest{
			JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "resources/read", Params: params,
		})
		if reply.Error != nil {
			t.Fatal(reply.Error)
		}
		contents := reply.Result.(map[string]any)["contents"].([]ResourcePayload)
		if len(contents) != 1 || contents[0].URI != uri || contents[0].Text != "same content" {
			t.Fatalf("unexpected resource contents: %#v", contents)
		}
	}
}
