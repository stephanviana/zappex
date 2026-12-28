package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// ToolContent represents one MCP call result entry (text, image, or binary resource).
type ToolContent struct {
	Type     string           `json:"type"`
	Text     string           `json:"text,omitempty"`
	MIME     string           `json:"mimeType,omitempty"`
	Data     string           `json:"data,omitempty"`
	Resource *ResourcePayload `json:"resource,omitempty"`
}

// ResourcePayload holds inline resource bytes or text returned from a tool or resource read.
type ResourcePayload struct {
	URI      string `json:"uri"`
	MIMEType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

// CallResult is the MCP tools/call return structure.
type CallResult struct {
	IsError bool          `json:"isError,omitempty"`
	Content []ToolContent `json:"content"`
}

// ToolAnnotations advertises read-only / destructive hints to MCP hosts.
type ToolAnnotations struct {
	ReadOnlyHint    *bool `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool `json:"idempotentHint,omitempty"`
}

// ToolDef declares a registered MCP tool.
type ToolDef struct {
	Name        string
	Description string
	InputSchema map[string]any
	Annotations *ToolAnnotations
	Handler     func(ctx context.Context, args json.RawMessage) (CallResult, error)
}

// ResourceDef declares a readable MCP resource URI.
type ResourceDef struct {
	URI         string
	Name        string
	Description string
	MIMEType    string
	Read        func(ctx context.Context) (ResourcePayload, error)
}

// StdioServer implements the JSON-RPC 2.0 MCP stdio protocol cleanly without external runtime dependencies.
type StdioServer struct {
	onInitialize func(context.Context, string, string)
	onClose      func()
	name         string
	version      string
	tools        map[string]ToolDef
	toolOrder    []string
	resources    map[string]ResourceDef
	resOrder     []string

	writeMu  sync.Mutex
	cancelMu sync.Mutex
	inflight map[string]context.CancelFunc
}

// NewStdioServer creates an MCP JSON-RPC stdio server.
func NewStdioServer(name, version string) *StdioServer {
	return &StdioServer{
		name:      name,
		version:   version,
		tools:     make(map[string]ToolDef),
		resources: make(map[string]ResourceDef),
		inflight:  make(map[string]context.CancelFunc),
	}
}

// RegisterTool adds a tool definition to the server registry.
func (s *StdioServer) RegisterTool(def ToolDef) {
	if _, exists := s.tools[def.Name]; !exists {
		s.toolOrder = append(s.toolOrder, def.Name)
	}
	s.tools[def.Name] = def
}

// RegisterResource adds a resource endpoint to the server registry.
func (s *StdioServer) RegisterResource(def ResourceDef) {
	if _, exists := s.resources[def.URI]; !exists {
		s.resOrder = append(s.resOrder, def.URI)
	}
	s.resources[def.URI] = def
}

// ToolNames returns all registered tool names in registration order.
func (s *StdioServer) ToolNames() []string {
	out := make([]string, len(s.toolOrder))
	copy(out, s.toolOrder)
	return out
}

// Serve runs the NDJSON JSON-RPC message loop over in/out until EOF or ctx cancellation.
func (s *StdioServer) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	if s.onClose != nil {
		defer s.onClose()
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	var wg sync.WaitGroup
	defer wg.Wait()

	for scanner.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.writeResponse(out, rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "Parse error"},
			})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			s.handleNotification(req)
			continue
		}
		lineCopy := append([]byte(nil), line...)
		wg.Add(1)
		go func(r rpcRequest, _ []byte) {
			defer wg.Done()
			reqKey := string(r.ID)
			rCtx, cancel := context.WithCancel(ctx)
			s.cancelMu.Lock()
			s.inflight[reqKey] = cancel
			s.cancelMu.Unlock()
			defer func() {
				cancel()
				s.cancelMu.Lock()
				delete(s.inflight, reqKey)
				s.cancelMu.Unlock()
			}()
			resp := s.handleRequest(rCtx, r)
			s.writeResponse(out, resp)
		}(req, lineCopy)
	}
	return scanner.Err()
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *StdioServer) handleNotification(req rpcRequest) {
	if req.Method == "notifications/cancelled" {
		var params struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(req.Params, &params) == nil && len(params.RequestID) > 0 {
			s.cancelMu.Lock()
			if cancel, ok := s.inflight[string(params.RequestID)]; ok {
				cancel()
			}
			s.cancelMu.Unlock()
		}
	}
}

func (s *StdioServer) handleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if s.onInitialize != nil {
			s.onInitialize(ctx, p.ClientInfo.Name, p.ClientInfo.Version)
		}
		pv := "2024-11-05"
		if p.ProtocolVersion != "" {
			pv = p.ProtocolVersion
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": pv,
				"instructions":    orderInstructions,
				"capabilities": map[string]any{
					"tools":     map[string]any{},
					"resources": map[string]any{},
				},
				"serverInfo": map[string]string{
					"name":    s.name,
					"version": s.version,
				},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		list := make([]map[string]any, 0, len(s.toolOrder))
		for _, name := range s.toolOrder {
			t := s.tools[name]
			entry := map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.InputSchema,
			}
			if t.Annotations != nil {
				entry["annotations"] = t.Annotations
			}
			list = append(list, entry)
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": list}}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "Invalid tool call params"}}
		}
		tool, ok := s.tools[p.Name]
		if !ok {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: fmt.Sprintf("Unknown tool: %s", p.Name)}}
		}
		args := p.Arguments
		if len(args) == 0 {
			args = json.RawMessage(`{}`)
		}
		if err := validateToolArguments(args, tool.InputSchema); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: errorResult(err)}
		}
		res, err := tool.Handler(ctx, args)
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: errorResult(err)}
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: res}
	case "resources/list":
		list := make([]map[string]any, 0, len(s.resOrder))
		for _, uri := range s.resOrder {
			r := s.resources[uri]
			list = append(list, map[string]any{
				"uri":         r.URI,
				"name":        r.Name,
				"description": r.Description,
				"mimeType":    r.MIMEType,
			})
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": list}}
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "Invalid resource params"}}
		}
		res, ok := s.resources[p.URI]
		if !ok {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32002, Message: "Resource not found"}}
		}
		item, err := res.Read(ctx)
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"contents": []ResourcePayload{item}}}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "Method not found: " + req.Method}}
	}
}

func (s *StdioServer) writeResponse(out io.Writer, resp rpcResponse) {
	encoded, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = out.Write(append(encoded, '\n'))
}

func jsonResult(value any) CallResult {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return errorResult(err)
	}
	return CallResult{
		Content: []ToolContent{{Type: "text", Text: string(encoded)}},
	}
}

func errorResult(err error) CallResult {
	msg := "Operação recusada."
	if err != nil {
		msg = err.Error()
	}
	return CallResult{
		IsError: true,
		Content: []ToolContent{{Type: "text", Text: msg}},
	}
}

func boolPtr(v bool) *bool { return &v }
