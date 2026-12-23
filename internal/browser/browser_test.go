package browser

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestConfigProfilesAndSettingsPersistence(t *testing.T) {
	home := t.TempDir()
	browserHome := filepath.Join(home, "custom-browser")
	t.Setenv("FLASHFLOW_HOME", home)
	t.Setenv("FLASHFLOW_BROWSER_HOME", browserHome)
	t.Setenv("FLASHFLOW_BROWSER_PROFILE", "")
	t.Setenv("FLASHFLOW_BROWSER_CHROME", "")
	t.Setenv("FLASHFLOW_DOWNLOADS_DIR", filepath.Join(home, "Downloads"))

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Home != browserHome || cfg.ActiveProfile != DefaultProfileName {
		t.Fatalf("unexpected default config: %#v", cfg)
	}

	fakeChrome := filepath.Join(t.TempDir(), "chrome-bin")
	if err := os.WriteFile(fakeChrome, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg, err = SaveBrowserExecutable(cfg, fakeChrome)
	if err != nil || cfg.Executable != fakeChrome {
		t.Fatalf("save executable failed: %#v err=%v", cfg, err)
	}
	cfg, err = SaveBrowserProfile(cfg, "conta-principal")
	if err != nil || cfg.ActiveProfile != "conta-principal" || !strings.HasSuffix(cfg.Profile, filepath.Join("profiles", "conta-principal")) {
		t.Fatalf("save profile failed: %#v err=%v", cfg, err)
	}
	if _, err := SaveBrowserProfile(cfg, "../bad"); !IsCode(err, "invalid_profile") {
		t.Fatalf("expected invalid_profile error, got %v", err)
	}

	reloaded, err := LoadConfig()
	if err != nil || reloaded.Executable != fakeChrome || reloaded.ActiveProfile != "conta-principal" {
		t.Fatalf("reloaded settings mismatch: %#v err=%v", reloaded, err)
	}
}

func TestLocksAndDevToolsActivePortParsing(t *testing.T) {
	home := t.TempDir()
	rel1, err := ReserveBrowser(home)
	if err != nil {
		t.Fatalf("first reserve failed: %v", err)
	}
	if _, err := ReserveBrowser(home); !IsCode(err, "browser_busy") {
		t.Fatalf("expected browser_busy while locked, got %v", err)
	}
	rel1()
	rel2, err := ReserveBrowser(home)
	if err != nil {
		t.Fatalf("reserve after release failed: %v", err)
	}
	rel2()

	// Interrupted reservations require explicit review even if the PID is dead.
	deadRaw := []byte(`{"pid":9999999,"at":1}`)
	_ = os.WriteFile(filepath.Join(home, "worker.lock"), deadRaw, 0o600)
	if _, err := AcquireWorkerLock(home); !IsCode(err, "worker_running") {
		t.Fatalf("interrupted lock must remain: %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(home, "worker.lock"))
	if string(after) != string(deadRaw) {
		t.Fatal("interrupted reservation changed")
	}

	prof := t.TempDir()
	_ = os.WriteFile(filepath.Join(prof, "DevToolsActivePort"), []byte("9222\n/devtools/browser/abc-123\n"), 0o600)
	ep, err := ReadProfileEndpoint(prof)
	if err != nil || ep.Port != 9222 || ep.WSURL != "ws://127.0.0.1:9222/devtools/browser/abc-123" {
		t.Fatalf("unexpected endpoint: %#v err=%v", ep, err)
	}
}

type fakeCDPServer struct {
	mu           sync.Mutex
	url          string
	composerText string
	uploaded     []string
}

func (f *fakeCDPServer) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 * 1024 * 1024)

	var writeMu sync.Mutex
	sendJSON := func(v any) {
		raw, _ := json.Marshal(v)
		writeMu.Lock()
		_ = conn.Write(r.Context(), websocket.MessageText, raw)
		writeMu.Unlock()
	}

	for {
		_, raw, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		var req struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(raw, &req)
		switch req.Method {
		case "Browser.getVersion":
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"product": "Chrome/138"}})
		case "Target.getTargets":
			f.mu.Lock()
			curURL := f.url
			f.mu.Unlock()
			sendJSON(map[string]any{
				"id": req.ID,
				"result": map[string]any{
					"targetInfos": []TargetInfo{
						{TargetID: "t-other", Type: "page", URL: "https://example.com"},
						{TargetID: "t-flow", Type: "page", URL: curURL},
					},
				},
			})
		case "Target.attachToTarget":
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"sessionId": "s-flow"}})
		case "Page.enable", "Runtime.enable", "DOM.enable", "Network.enable", "Page.setInterceptFileChooserDialog", "Target.activateTarget":
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{}})
		case "Browser.getWindowForTarget":
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"windowId": 1, "bounds": map[string]any{"windowState": "normal"}}})
		case "Input.insertText":
			var p struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(req.Params, &p)
			f.mu.Lock()
			f.composerText = p.Text
			f.mu.Unlock()
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{}})
		case "DOM.setFileInputFiles":
			var p struct {
				Files []string `json:"files"`
			}
			_ = json.Unmarshal(req.Params, &p)
			f.mu.Lock()
			f.uploaded = append(f.uploaded, p.Files...)
			f.mu.Unlock()
			sendJSON(map[string]any{"id": req.ID, "result": map[string]any{}})
		case "Runtime.evaluate":
			var p struct {
				Expr string `json:"expression"`
			}
			_ = json.Unmarshal(req.Params, &p)
			switch {
			case strings.Contains(p.Expr, "document.readyState"):
				sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": "complete"}}})
			case strings.Contains(p.Expr, "requestAnimationFrame"):
				sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": true}}})
			case strings.Contains(p.Expr, "ProseMirror-trailingBreak"):
				f.mu.Lock()
				txt := f.composerText
				f.mu.Unlock()
				sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": txt}}})
			case strings.Contains(p.Expr, `document.execCommand("delete"`):
				f.mu.Lock()
				f.composerText = ""
				f.mu.Unlock()
				sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": true}}})
			case strings.Contains(p.Expr, "trigger-upload"):
				go func() {
					sendJSON(map[string]any{
						"sessionId": "s-flow",
						"method":    "Page.fileChooserOpened",
						"params":    map[string]any{"backendNodeId": 42},
					})
				}()
				sendJSON(map[string]any{"id": req.ID, "result": map[string]any{"result": map[string]any{"value": true}}})
			default:
				f.mu.Lock()
				curURL := f.url
				f.mu.Unlock()
				sendJSON(map[string]any{
					"id": req.ID,
					"result": map[string]any{
						"result": map[string]any{
							"value": map[string]any{
								"url":            curURL,
								"hasComposer":    true,
								"hasGrid":        true,
								"tileCount":      2,
								"progressBusy":   false,
								"visiblePctBusy": false,
							},
						},
					},
				})
			}
		}
	}
}

func TestCDPClientTargetSelectionSessionAndUpload(t *testing.T) {
	fake := &fakeCDPServer{url: "https://flow.google.com/project/proj-abc?hl=en"}
	ts := httptest.NewServer(http.HandlerFunc(fake.serveWS))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/devtools/browser/test"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := DialCDP(ctx, wsURL)
	if err != nil {
		t.Fatalf("dial cdp: %v", err)
	}
	defer client.Close()

	sess, target, err := client.SelectOrOpenFlowPage(ctx, "proj-abc")
	if err != nil || target.TargetID != "t-flow" {
		t.Fatalf("select target: %#v err=%v", target, err)
	}
	snap, err := RequireIdleProject(ctx, sess, "proj-abc")
	if err != nil || snap.State != "ready" || snap.ProjectID != "proj-abc" || snap.TileCount != 2 {
		t.Fatalf("unexpected snapshot: %#v err=%v", snap, err)
	}
	if err := sess.EnsureBrowserRendering(ctx); err != nil {
		t.Fatalf("ensure rendering: %v", err)
	}
	if err := SetExactPrompt(ctx, sess, "Um frasco   iluminado", 2*time.Second); err != nil {
		t.Fatalf("set exact prompt: %v", err)
	}
	if err := sess.UploadFilesViaChooser(ctx, `Boolean("trigger-upload")`, []string{"/tmp/ref.png"}); err != nil {
		t.Fatalf("upload via chooser: %v", err)
	}
	if len(fake.uploaded) != 1 || fake.uploaded[0] != "/tmp/ref.png" {
		t.Fatalf("expected uploaded file, got %#v", fake.uploaded)
	}
}
