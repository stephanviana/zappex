package mcp

import (
	"flashflow/internal/browser"
	"flashflow/internal/flowexec"
)

// NewFlashFlowServer constructs the unified FlashFlow MCP stdio server wired to local HTTP API.
func NewFlashFlowServer(apiURL, defaultWorkspace string) (*StdioServer, error) {
	client, err := NewAgentClient(apiURL)
	if err != nil {
		return nil, err
	}
	srv := NewStdioServer("flashflow", "0.2.0")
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
	return srv, nil
}
