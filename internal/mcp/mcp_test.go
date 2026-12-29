package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"zappex/internal/library"
	"zappex/internal/orders"
	"zappex/internal/paths"
	"zappex/internal/security"
	"zappex/internal/server"
)

func pngSample() []byte {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 0x90, 0x77, 0x53, 0xde}
}

type stdioRPCClient struct {
	t      *testing.T
	writer io.WriteCloser
	reader *bufio.Scanner
	nextID int
}

func (c *stdioRPCClient) call(method string, params any) map[string]any {
	c.t.Helper()
	c.nextID++
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      c.nextID,
		"method":  method,
		"params":  params,
	}
	encoded, _ := json.Marshal(req)
	if _, err := c.writer.Write(append(encoded, '\n')); err != nil {
		c.t.Fatalf("write rpc %s: %v", method, err)
	}
	if !c.reader.Scan() {
		c.t.Fatalf("eof waiting response for %s (err=%v)", method, c.reader.Err())
	}
	var resp map[string]any
	if err := json.Unmarshal(c.reader.Bytes(), &resp); err != nil {
		c.t.Fatalf("decode rpc %s: %v raw=%s", method, err, c.reader.Text())
	}
	if resp["error"] != nil {
		c.t.Fatalf("rpc error on %s: %#v", method, resp["error"])
	}
	return resp["result"].(map[string]any)
}

func (c *stdioRPCClient) callTool(name string, args any) map[string]any {
	c.t.Helper()
	res := c.call("tools/call", map[string]any{"name": name, "arguments": args})
	if isErr, _ := res["isError"].(bool); isErr {
		c.t.Fatalf("tool %s returned error: %#v", name, res)
	}
	return res
}

func TestZappexMCPStdioEndToEnd(t *testing.T) {
	source := t.TempDir()
	t.Setenv("ZAPPEX_RULES_PACKAGE", source)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "biblioteca")
	if err := library.WriteDraft(source, map[string]string{"base.md": "Regras externas", "formatos/full-pov.md": "# Full POV"}); err != nil {
		t.Fatal(err)
	}

	srv, err := server.New(ctx, server.Config{
		Addr: "127.0.0.1:0",
		Paths: paths.DesktopPaths{
			RootDir:      tmp,
			DatabasePath: filepath.Join(tmp, "app.sqlite"),
			MaterialsDir: filepath.Join(tmp, "materials"),
			LibraryDir:   libDir,
			DownloadsDir: tmp,
			VideosDir:    filepath.Join(tmp, "videos"),
		},
	})
	if err != nil {
		t.Fatalf("server new: %v", err)
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("server start: %v", err)
	}
	defer func() {
		sCtx, sCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer sCancel()
		_ = srv.Shutdown(sCtx)
	}()

	// Open management session and seed one authorized executor, material, and order.
	baseURL := srv.BaseURL()
	sessResp, err := http.Get(baseURL + "/orders")
	if err != nil {
		t.Fatalf("open session: %v", err)
	}
	sessResp.Body.Close()
	cookie := sessResp.Cookies()[0]

	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub := security.PublicKey{
		KTY: "EC",
		CRV: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.X.FillBytes(make([]byte, 32))),
		Y:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.Y.FillBytes(make([]byte, 32))),
	}
	receipt, err := srv.ClientStore().StartPairing(ctx, security.BrowserExecutorID, pub, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if _, err := srv.ClientStore().ApprovePairing(ctx, receipt.RequestID, receipt.Code, time.Now().UnixMilli()); err != nil {
		t.Fatalf("approve pairing: %v", err)
	}

	upReq, _ := http.NewRequest(http.MethodPost, baseURL+"/manage/materials", bytes.NewReader(pngSample()))
	upReq.Header.Set("x-flow-management", "1")
	upReq.Header.Set("origin", baseURL)
	upReq.Header.Set("x-flow-filename", "hero.png")
	upReq.AddCookie(cookie)
	upResp, _ := http.DefaultClient.Do(upReq)
	var upOut struct {
		Material struct {
			ID string `json:"id"`
		} `json:"material"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&upOut)
	upResp.Body.Close()

	prodID := uuid.NewString()
	orderPayload, _ := json.Marshal(orders.OrderDraft{
		ID:         uuid.NewString(),
		Name:       "MCP Order",
		ImageModel: orders.DefaultImageModel,
		VideoModel: orders.DefaultOrderVideoModel,
		Products: []orders.OrderProduct{
			{
				ID:          prodID,
				Name:        "Sérum MCP",
				Materials:   []string{upOut.Material.ID},
				ReferenceID: upOut.Material.ID,
				Groups:      []orders.OrderGroup{{ID: uuid.NewString(), Format: "full-pov", Count: 1}},
			},
		},
	})
	crReq, _ := http.NewRequest(http.MethodPost, baseURL+"/manage/orders", bytes.NewReader(orderPayload))
	crReq.Header.Set("Content-Type", "application/json")
	crReq.Header.Set("x-flow-management", "1")
	crReq.Header.Set("origin", baseURL)
	crReq.AddCookie(cookie)
	crResp, _ := http.DefaultClient.Do(crReq)
	crResp.Body.Close()
	if crResp.StatusCode != 200 {
		t.Fatalf("create order status %d", crResp.StatusCode)
	}

	// Wire StdioServer over pipes.
	wsDir := filepath.Join(tmp, "pedidos")
	mcpSrv, err := NewZappexServer(baseURL, wsDir)
	if err != nil {
		t.Fatalf("new zappex mcp server: %v", err)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	defer inW.Close()
	defer outW.Close()

	go func() { _ = mcpSrv.Serve(ctx, inR, outW) }()

	scanner := bufio.NewScanner(outR)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	rpc := &stdioRPCClient{t: t, writer: inW, reader: scanner}

	initRes := rpc.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "clientInfo": map[string]any{"name": "Cliente genérico", "version": "1.0"}})
	if initRes["protocolVersion"] != "2024-11-05" {
		t.Fatalf("unexpected protocolVersion: %#v", initRes)
	}
	if instructions, _ := initRes["instructions"].(string); !strings.Contains(instructions, "zappex_wait_order") {
		t.Fatal("missing order monitoring instructions")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(srv.MCPAgents()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if agents := srv.MCPAgents(); len(agents) != 1 || agents[0].Name != "Cliente genérico" {
		t.Fatal(agents)
	}
	toolsRes := rpc.call("tools/list", map[string]any{})
	toolsList := toolsRes["tools"].([]any)
	if len(toolsList) != 46 {
		t.Fatalf("expected 46 unified MCP tools registered, got %d", len(toolsList))
	}

	// Check zappex_list_orders & zappex_read_material.
	listRes := rpc.callTool("zappex_list_orders", map[string]any{})
	listText := listRes["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(listText, "MCP Order") {
		t.Fatalf("expected MCP Order in list: %s", listText)
	}
	legacyList := rpc.callTool("flashflow_list_orders", map[string]any{})
	legacyText := legacyList["content"].([]any)[0].(map[string]any)["text"].(string)
	if legacyText != listText {
		t.Fatalf("legacy alias returned different orders: %s", legacyText)
	}

	matRes := rpc.callTool("zappex_read_material", map[string]any{"number": 1, "materialId": upOut.Material.ID})
	matItem := matRes["content"].([]any)[0].(map[string]any)
	if matItem["type"] != "image" || matItem["mimeType"] != "image/png" {
		t.Fatalf("expected PNG image tool result, got %#v", matItem)
	}

	// Checkout -> fill preparacao.json -> publish execute=true -> zappex_wait_order.
	chkRes := rpc.callTool("zappex_checkout", map[string]any{"number": 1})
	chkText := chkRes["content"].([]any)[0].(map[string]any)["text"].(string)
	var chk CheckoutResult
	_ = json.Unmarshal([]byte(chkText), &chk)
	if chk.PreparationFile == "" || len(chk.VariationPlan) != 1 {
		t.Fatalf("unexpected checkout result: %#v", chk)
	}

	var initialDraft orders.OrderPublication
	draftBytes, err := os.ReadFile(chk.PreparationFile)
	if err != nil || json.Unmarshal(draftBytes, &initialDraft) != nil {
		t.Fatal(err)
	}
	if len(initialDraft.Products[0].Variations[0].Scenes) != 0 {
		t.Fatal("draft imposed fixed scenes")
	}
	if chk.Order.PreparationMode != orders.FlexiblePreparation {
		t.Fatal(chk.Order.PreparationMode)
	}
	if err := library.WriteDraft(source, map[string]string{"base.md": "Regras atualizadas"}); err != nil {
		t.Fatal(err)
	}
	captured := rpc.callTool("zappex_library_read", map[string]any{"path": "base.md", "revision": chk.Context.Revision})
	if !strings.Contains(captured["content"].([]any)[0].(map[string]any)["text"].(string), "Regras externas") {
		t.Fatal("checkout lost its original rules")
	}
	current := rpc.callTool("zappex_library_read", map[string]any{"path": "base.md"})
	if !strings.Contains(current["content"].([]any)[0].(map[string]any)["text"].(string), "Regras atualizadas") {
		t.Fatal("new package not visible")
	}
	if _, err := os.Stat(libDir); !os.IsNotExist(err) {
		t.Fatal("checkout initialized personal directory")
	}

	rpc.callTool("zappex_renew", map[string]any{"orderId": chk.Order.ID, "leaseId": chk.LeaseID})
	rpc.callTool("zappex_renew", map[string]any{"number": 1, "leaseId": chk.LeaseID})
	rawPrep, _ := os.ReadFile(chk.PreparationFile)
	var prep orders.OrderPublication
	_ = json.Unmarshal(rawPrep, &prep)
	prep.Products[0].Variations[0].Scenes = []orders.Scene{
		{ID: "hook", ImagePrompt: "Mão segurando frasco iluminado", Copy: "Pare agora", VideoPrompt: "Fala Pare agora"},
		{ID: "body", ReuseImageFrom: "hook", Copy: "Veja o brilho", VideoPrompt: "Fala Veja o brilho"},
		{ID: "cta", ReuseImageFrom: "hook", Copy: "Garanta já", VideoPrompt: "Fala Garanta já"},
	}
	updatedRaw, _ := json.MarshalIndent(prep, "", "  ")
	_ = os.WriteFile(chk.PreparationFile, updatedRaw, 0o600)

	pubRes := rpc.callTool("zappex_publish", map[string]any{
		"number":         1,
		"execute":        true,
		"userAuthorized": true,
	})
	pubText := pubRes["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(pubText, `"state": "dispatched"`) {
		t.Fatalf("expected dispatched order after publish execute=true, got %s", pubText)
	}

	waitRes := rpc.callTool("zappex_wait_order", map[string]any{"order": 1, "waitSeconds": 0})
	waitText := waitRes["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(waitText, `"orderState": "dispatched"`) {
		t.Fatalf("unexpected monitor snapshot: %s", waitText)
	}

	contextResult := rpc.callTool("zappex_creative_context", map[string]any{})
	if !strings.Contains(contextResult["content"].([]any)[0].(map[string]any)["text"].(string), "base.md") {
		t.Fatal("missing creative rules")
	}
	sourceFile := filepath.Join(tmp, "import.png")
	if err := os.WriteFile(sourceFile, pngSample(), 0600); err != nil {
		t.Fatal(err)
	}
	imported := rpc.callTool("zappex_import_material", map[string]any{"path": sourceFile})
	if !strings.Contains(imported["content"].([]any)[0].(map[string]any)["text"].(string), "material") {
		t.Fatal(imported)
	}
	productionID := uuid.NewString()
	direct := rpc.callTool("zappex_create_production", map[string]any{"production": orders.Production{
		ID: productionID, Name: "Produção livre", ReferenceID: upOut.Material.ID, Scenes: []orders.Scene{
			{ID: "opening", Name: "Abertura", ImagePrompt: "Fotografia livre", VideoPrompt: "Direção livre"},
			{ID: "end", Name: "Final", ReuseImageFrom: "opening", VideoPrompt: "Final livre"},
		}}})
	if !strings.Contains(direct["content"].([]any)[0].(map[string]any)["text"].(string), `"state": "prepared"`) {
		t.Fatal(direct)
	}
	rpc.callTool("zappex_approve", map[string]any{"number": productionID, "userAuthorized": true})
	rpc.callTool("zappex_list_videos", map[string]any{})
	resRead := rpc.call("resources/read", map[string]any{"uri": "zappex://library/status"})
	contents := resRead["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("expected library resource content, got %#v", contents)
	}
	_ = inW.Close()
	deadline = time.Now().Add(5 * time.Second)
	for len(srv.MCPAgents()) > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(srv.MCPAgents()) != 0 {
		t.Fatal("closed MCP still shown")
	}

}
