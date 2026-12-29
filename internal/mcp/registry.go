package mcp

import (
	"context"
	"strings"

	"zappex/internal/browser"
	"zappex/internal/flowexec"
)

// NewZappexServer constructs the unified Zappex MCP stdio server wired to local HTTP API.
func NewZappexServer(apiURL, defaultWorkspace string) (*StdioServer, error) {
	client, err := NewAgentClient(apiURL)
	if err != nil {
		return nil, err
	}
	srv := NewStdioServer("zappex", "0.2.0")
	runtime := flowexec.NewRuntime(browser.LoadConfig, func() string { return client.baseURL })
	presence := &agentPresence{api: client}
	srv.onInitialize = presence.start
	srv.onClose = func() { presence.close(); runtime.Close() }
	registerBrowserTools(srv, runtime, client)
	registerProductionTools(srv, client)
	registerOrderTools(srv, client, defaultWorkspace)
	registerLibraryAndDispatchTools(srv, client)
	registerTakeAndRevisionTools(srv, client)
	registerQueueAndRecoveryTools(srv, client)
	registerLegacyNames(srv)
	return srv, nil
}

// Keep old calls working without advertising duplicate tools or resources.
func registerLegacyNames(srv *StdioServer) {
	for _, name := range srv.ToolNames() {
		legacy := "flashflow_" + strings.TrimPrefix(name, "zappex_")
		def := srv.tools[name]
		def.Name = legacy
		srv.tools[legacy] = def
	}
	for _, uri := range srv.resOrder {
		legacy := "flashflow://" + strings.TrimPrefix(uri, "zappex://")
		def := srv.resources[uri]
		read := def.Read
		def.URI = legacy
		def.Read = func(ctx context.Context) (ResourcePayload, error) {
			payload, err := read(ctx)
			payload.URI = legacy
			return payload, err
		}
		srv.resources[legacy] = def
	}
}
