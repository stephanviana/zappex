package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/orders"
	"flow-batch-automator/desktop/internal/paths"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

func pngFixture() []byte {
	return []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0, 0x90, 0x77, 0x53, 0xde}
}

func setupTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	tmp := t.TempDir()
	libDir := filepath.Join(tmp, "biblioteca")

	sampleAnim := "```text\nShot {{duracao_segundos}}s vertical. Dialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage.\n```"
	cloneAnim := "```text\nShot {{duracao_segundos}}s. {{direcao}} Dialogue: \"{{fala}}\"\nVisual exclusions: pure uninterrupted footage.\n```"
	files := library.EmptyModules()
	files["base.md"] = library.BaseDocumentText(map[string]string{
		"common": "Regras gerais de vídeo.",
		"copy":   "Copy em português natural.",
		"image":  "Enquadramento 9:16 limpo.",
		"animation": strings.Join([]string{
			"## Fábrica — gancho\n\n" + sampleAnim,
			"## Esteira inclinada — gancho\n\n" + sampleAnim,
			"## Fábrica Trio — gancho\n\n" + sampleAnim,
			"## Fábrica Cascata — gancho\n\n" + sampleAnim,
			"## Vendedora — apresentacao\n\n" + sampleAnim,
			"## POV — mao segurando produto\n\n" + sampleAnim,
			"## Clonagem — direcao\n\n" + cloneAnim,
		}, "\n\n"),
	})
	for _, id := range library.BuiltinFormatIDs {
		files["formatos/"+id+".md"] = "# " + library.BuiltinFormatLabels[id] + "\nDiretrizes."
	}
	if err := library.WriteDraft(libDir, files); err != nil {
		t.Fatalf("seed lib: %v", err)
	}

	srv, err := New(context.Background(), Config{
		Addr: "127.0.0.1:0",
		Paths: paths.DesktopPaths{
			RootDir:      tmp,
			DatabasePath: filepath.Join(tmp, "flashflow.sqlite"),
			MaterialsDir: filepath.Join(tmp, "materials"),
			LibraryDir:   libDir,
			DownloadsDir: tmp,
			VideosDir:    filepath.Join(tmp, "videos"),
		},
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return srv, srv.BaseURL()
}

type executorTestClient struct {
	t        *testing.T
	baseURL  string
	host     string
	clientID string
	priv     *ecdsa.PrivateKey
	pub      security.PublicKey
	httpC    *http.Client
}

func newExecutorTestClient(t *testing.T, baseURL string) *executorTestClient {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen p256: %v", err)
	}
	xb := priv.PublicKey.X.FillBytes(make([]byte, 32))
	yb := priv.PublicKey.Y.FillBytes(make([]byte, 32))
	u, _ := url.Parse(baseURL)
	return &executorTestClient{
		t:       t,
		baseURL: baseURL,
		host:    u.Host,
		priv:    priv,
		pub: security.PublicKey{
			KTY: "EC",
			CRV: "P-256",
			X:   base64.RawURLEncoding.EncodeToString(xb),
			Y:   base64.RawURLEncoding.EncodeToString(yb),
		},
		httpC: &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *executorTestClient) rawPost(path string, body []byte) (*http.Response, []byte) {
	req, _ := http.NewRequest(http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-flow-executor", security.BrowserExecutorID)
	req.Header.Set("origin", c.baseURL)
	resp, err := c.httpC.Do(req)
	if err != nil {
		c.t.Fatalf("post %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

func (c *executorTestClient) signChallenge(method, target string, body []byte) (string, string) {
	chReq, _ := json.Marshal(map[string]string{
		"clientId":   c.clientID,
		"method":     method,
		"target":     target,
		"bodyDigest": security.BodyDigest(body),
	})
	resp, raw := c.rawPost("/api/challenges", chReq)
	if resp.StatusCode != 200 {
		c.t.Fatalf("challenge status %d: %s", resp.StatusCode, string(raw))
	}
	var ch security.Challenge
	if err := json.Unmarshal(raw, &ch); err != nil {
		c.t.Fatalf("decode challenge: %v", err)
	}
	payload, _ := security.SignaturePayload(ch)
	digest := sha256.Sum256([]byte(payload))
	r, s, _ := ecdsa.Sign(rand.Reader, c.priv, digest[:])
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return ch.ChallengeID, base64.RawURLEncoding.EncodeToString(sig)
}

func (c *executorTestClient) callSigned(method, target string, payload any) (int, []byte) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	chID, sig := c.signChallenge(method, target, body)
	req, _ := http.NewRequest(method, c.baseURL+target, bytes.NewReader(body))
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("x-flow-executor", security.BrowserExecutorID)
	req.Header.Set("origin", c.baseURL)
	req.Header.Set("x-flow-client", c.clientID)
	req.Header.Set("x-flow-challenge", chID)
	req.Header.Set("x-flow-signature", sig)
	resp, err := c.httpC.Do(req)
	if err != nil {
		c.t.Fatalf("signed %s %s: %v", method, target, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func openManageCookie(t *testing.T, baseURL string) *http.Cookie {
	t.Helper()
	resp, err := http.Get(baseURL + "/orders")
	if err != nil {
		t.Fatalf("GET /orders: %v", err)
	}
	resp.Body.Close()
	for _, c := range resp.Cookies() {
		if c.Name == "flow_session" {
			return c
		}
	}
	t.Fatal("missing flow_session cookie from /orders")
	return nil
}

func manageCall(t *testing.T, baseURL string, cookie *http.Cookie, method, path string, body any) (int, []byte) {
	t.Helper()
	var bodyBytes []byte
	if body != nil {
		bodyBytes, _ = json.Marshal(body)
	}
	req, _ := http.NewRequest(method, baseURL+path, bytes.NewReader(bodyBytes))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("x-flow-management", "1")
	req.Header.Set("origin", baseURL)
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("manage %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func TestEndToEndHTTPAndWebSocketExecution(t *testing.T) {
	_, baseURL := setupTestServer(t)

	// Unauthenticated /manage call must fail cleanly.
	unauthResp, _ := http.Get(baseURL + "/manage/status")
	unauthResp.Body.Close()
	if unauthResp.StatusCode != 403 {
		t.Fatalf("expected 403 without x-flow-management, got %d", unauthResp.StatusCode)
	}

	cookie := openManageCookie(t, baseURL)

	// 1. Pair & approve P-256 flow-browser executor.
	exec := newExecutorTestClient(t, baseURL)
	pairBody, _ := json.Marshal(map[string]any{"publicKey": exec.pub})
	pResp, pRaw := exec.rawPost("/api/pairing", pairBody)
	if pResp.StatusCode != 200 {
		t.Fatalf("pairing status %d: %s", pResp.StatusCode, string(pRaw))
	}
	var receipt security.PairingReceipt
	_ = json.Unmarshal(pRaw, &receipt)
	exec.clientID = receipt.ClientID

	appCode, _ := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/pairing/"+receipt.RequestID+"/approve", map[string]string{"code": receipt.Code})
	if appCode != 200 {
		t.Fatalf("approve pairing failed: %d", appCode)
	}
	stCode, idRaw := exec.callSigned(http.MethodGet, "/api/identity", nil)
	if stCode != 200 || !strings.Contains(string(idRaw), `"authorized":true`) {
		t.Fatalf("identity check failed (%d): %s", stCode, string(idRaw))
	}

	// 2. Upload material, create full-pov order, claim, publish & execute.
	upReq, _ := http.NewRequest(http.MethodPost, baseURL+"/manage/materials", bytes.NewReader(pngFixture()))
	upReq.Header.Set("x-flow-management", "1")
	upReq.Header.Set("origin", baseURL)
	upReq.Header.Set("x-flow-filename", "hero.png")
	upReq.AddCookie(cookie)
	upResp, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatalf("upload material: %v", err)
	}
	var upOut struct {
		Material struct {
			ID string `json:"id"`
		} `json:"material"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&upOut)
	upResp.Body.Close()

	prodID := uuid.NewString()
	orderID := uuid.NewString()
	createCode, createRaw := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/orders", orders.OrderDraft{
		ID:         orderID,
		Name:       "WS Pedido",
		ImageModel: orders.DefaultImageModel,
		VideoModel: orders.DefaultOrderVideoModel,
		Products: []orders.OrderProduct{
			{
				ID:          prodID,
				Name:        "Sérum WS",
				Materials:   []string{upOut.Material.ID},
				ReferenceID: upOut.Material.ID,
				Groups:      []orders.OrderGroup{{ID: uuid.NewString(), Format: "full-pov", Count: 1}},
			},
		},
	})
	if createCode != 200 {
		t.Fatalf("create order (%d): %s", createCode, string(createRaw))
	}

	_, claimRaw := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/orders/"+orderID+"/claim", map[string]any{"worker": "mcp-test"})
	var claimRes orders.ClaimResult
	_ = json.Unmarshal(claimRaw, &claimRes)
	_, ctxRaw := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/orders/"+orderID+"/context", map[string]string{"leaseId": claimRes.LeaseID})
	var libCtx orders.LibraryContext
	_ = json.Unmarshal(ctxRaw, &libCtx)
	plan, _ := orders.PlanVariations(claimRes.Order)

	pubCode, pubRaw := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/orders/"+orderID+"/prepare", orders.OrderPublication{
		LeaseID:         claimRes.LeaseID,
		LibraryRevision: libCtx.Revision,
		Products: []orders.PreparedProduct{
			{
				ID: prodID,
				Variations: []orders.PreparedVariation{
					{
						ID:        plan[0].ID,
						Name:      plan[0].Name,
						Format:    "full-pov",
						HookImage: &orders.CreativeImage{Prompt: "Mão com sérum", AspectRatio: "9:16"},
						Copy:      orders.TakeCopy{Hook: "Gancho", Body: "Corpo", CTA: "CTA"},
					},
				},
			},
		},
		Execution: &orders.OrderExecutionInput{ClientID: exec.clientID, UserAuthorized: true},
	})
	if pubCode != 200 {
		t.Fatalf("prepare+execute (%d): %s", pubCode, string(pubRaw))
	}

	// 3. Connect WebSocket with signed challenge and run the first dispatched take!
	wsURL := strings.Replace(baseURL, "http://", "ws://", 1) + "/ws"
	chID, sig := exec.signChallenge(http.MethodGet, "/ws", nil)
	wsConn, _, err := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{
			"Origin":          {baseURL},
			"X-Flow-Executor": {security.BrowserExecutorID},
		},
	})
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer wsConn.Close(websocket.StatusNormalClosure, "done")

	authMsg, _ := json.Marshal(map[string]any{
		"type":            "authenticate",
		"clientId":        exec.clientID,
		"challengeId":     chID,
		"signature":       sig,
		"protocolVersion": security.BrowserProtocolVersion,
	})
	_ = wsConn.Write(context.Background(), websocket.MessageText, authMsg)
	_, ackRaw, err := wsConn.Read(context.Background())
	if err != nil || !strings.Contains(string(ackRaw), `"type":"authenticated"`) {
		t.Fatalf("ws auth ack failed: %v raw=%s", err, string(ackRaw))
	}

	// Fetch dispatch, create ready batch, fetch reference, enqueue take #1, start queue.
	_, dRaw := exec.callSigned(http.MethodGet, "/api/dispatch", nil)
	var dList struct {
		Commands []batches.DispatchRecord `json:"commands"`
	}
	_ = json.Unmarshal(dRaw, &dList)
	if len(dList.Commands) != 1 {
		t.Fatalf("expected 1 open dispatch, got %s", string(dRaw))
	}
	cmd := dList.Commands[0].Command
	batchID, _ := batches.StableImportID([]string{"flow-dispatch-v1", exec.clientID, cmd.Manifest.ID})
	projectID := uuid.NewString()

	exec.callSigned(http.MethodPost, "/api/batches", batches.BatchAction{
		Action: "prepare",
		Draft:  &batches.BatchDraft{ID: batchID, Name: cmd.Name, Mode: "new-project"},
	})
	// Enable queue so claim settles cleanly.
	exec.callSigned(http.MethodPost, "/api/queue/control", map[string]string{"action": "start"})
	_, clRaw := exec.callSigned(http.MethodPost, "/api/batches", map[string]any{
		"action":           "claim",
		"id":               batchID,
		"expectedRevision": 0,
	})
	var clReply batches.BatchReply
	_ = json.Unmarshal(clRaw, &clReply)
	exec.callSigned(http.MethodPost, "/api/batches", batches.BatchAction{
		Action:       "settle",
		ID:           batchID,
		AttemptID:    clReply.AttemptID,
		Outcome:      "ready",
		ProjectID:    projectID,
		ProjectTitle: cmd.Name,
	})

	// Fetch material via POST /api/materials.
	mCode, mRaw := exec.callSigned(http.MethodPost, "/api/materials", map[string]string{
		"dispatchId": cmd.ID,
		"path":       cmd.References[0].Path,
	})
	if mCode != 200 || !strings.Contains(string(mRaw), `"image/png"`) {
		t.Fatalf("fetch material failed (%d): %s", mCode, string(mRaw))
	}

	refs := map[string]queue.FlowReference{}
	for _, take := range cmd.Manifest.Tasks {
		key, _ := batches.StableImportID([]string{"flow-import-v1", batchID, cmd.Manifest.ID, take.ID})
		asset, _ := batches.StableImportID([]string{"flow-browser-reference-v1", exec.clientID, key, cmd.References[0].SHA256})
		refs[take.ID] = queue.FlowReference{AssetID: asset, Name: cmd.References[0].Path, MIME: "image/png", Bytes: cmd.References[0].Size, SHA256: cmd.References[0].SHA256}
	}
	approvedTasks := queue.ApprovedTasks(cmd, batches.Batch{ID: batchID, ProjectID: &projectID}, refs)
	request := map[string]any{"requestId": cmd.Manifest.ID, "tasks": approvedTasks[:1]}
	if code, _ := exec.callSigned(http.MethodPost, "/api/queue", request); code == 200 {
		t.Fatal("partial import accepted")
	}
	original := approvedTasks[0].Original.VideoPrompt
	approvedTasks[0].Original.VideoPrompt = "changed"
	request["tasks"] = approvedTasks
	if code, _ := exec.callSigned(http.MethodPost, "/api/queue", request); code == 200 {
		t.Fatal("changed prompt accepted")
	}
	approvedTasks[0].Original.VideoPrompt = original
	eqCode, eqRaw := exec.callSigned(http.MethodPost, "/api/queue", request)
	if eqCode != 200 {
		t.Fatalf("enqueue failed %d %s", eqCode, eqRaw)
	}
	duCode, duRaw := exec.callSigned(http.MethodPost, "/api/dispatch", batches.DispatchUpdate{
		ID:      cmd.ID,
		State:   "queued",
		Message: "Registrado na fila do executor.",
	})
	if duCode != 200 {
		t.Fatalf("update dispatch queued (%d): %s", duCode, string(duRaw))
	}

	// Read live flow-execute pushed by QueueEngine over /ws!
	readCtx, cancelRead := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelRead()
	_, execRaw, err := wsConn.Read(readCtx)
	if err != nil {
		t.Fatalf("read flow-execute over ws: %v", err)
	}
	var execMsg queue.FlowExecuteMessage
	if err := json.Unmarshal(execRaw, &execMsg); err != nil || execMsg.Type != "flow-execute" {
		t.Fatalf("unexpected ws message: %s", string(execRaw))
	}

	reportSyntheticDownload(t, wsConn, execMsg)

	// Only the first of three takes was sent. It cannot complete the order.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, monRaw := manageCall(t, baseURL, cookie, http.MethodGet, "/manage/orders/"+orderID+"/monitor", nil)
		if strings.Contains(string(monRaw), "01-Gancho.mp4") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, monRaw := manageCall(t, baseURL, cookie, http.MethodGet, "/manage/orders/"+orderID+"/monitor", nil)
	if !strings.Contains(string(monRaw), `"status":"in_progress"`) || !strings.Contains(string(monRaw), `"expectedDownloads":3`) || !strings.Contains(string(monRaw), "01-Gancho.mp4") {
		t.Fatalf("expected partial monitor snapshot with MP4 path, got %s", string(monRaw))
	}

	// 4. Revoke client -> WS receives {"type":"revoked"} and disconnects.
	revCode, _ := manageCall(t, baseURL, cookie, http.MethodPost, "/manage/clients/"+exec.clientID+"/revoke", map[string]any{})
	if revCode != 200 {
		t.Fatalf("revoke failed: %d", revCode)
	}
	_, revFrame, _ := wsConn.Read(context.Background())
	if !strings.Contains(string(revFrame), `"revoked"`) {
		t.Fatalf("expected revoked ws frame, got %s", string(revFrame))
	}
}
