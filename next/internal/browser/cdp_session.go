package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PageSession represents an attached Chrome DevTools target page session.
type PageSession struct {
	client    *Client
	targetID  string
	sessionID string
}

// NewPageSession wraps an existing CDP Client, target ID, and flattened session ID.
func NewPageSession(client *Client, targetID, sessionID string) *PageSession {
	return &PageSession{client: client, targetID: targetID, sessionID: sessionID}
}

// Client returns the underlying multiplexed CDP client.
func (s *PageSession) Client() *Client { return s.client }

// TargetID returns the attached Chrome page target ID.
func (s *PageSession) TargetID() string { return s.targetID }

// SessionID returns the flattened CDP session ID for this target.
func (s *PageSession) SessionID() string { return s.sessionID }

// Call executes a CDP method scoped to this page session.
func (s *PageSession) Call(ctx context.Context, method string, params any, out any) error {
	return s.client.Call(ctx, s.sessionID, method, params, out)
}

// Subscribe listens for CDP events matching methodPrefix on this session (or browser-wide if requested).
func (s *PageSession) Subscribe(methodPrefix string, includeBrowserEvents bool) (<-chan CDPEvent, func()) {
	return s.client.Subscribe(s.sessionID, methodPrefix, includeBrowserEvents)
}

// EnableDomains turns on Page, Runtime, DOM, and Network events for automation and RPC sniffing.
func (s *PageSession) EnableDomains(ctx context.Context) error {
	for _, method := range []string{"Page.enable", "Runtime.enable", "DOM.enable", "Network.enable"} {
		if err := s.Call(ctx, method, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

// Eval evaluates a JavaScript expression returning a JSON-serializable value (awaiting Promises).
func (s *PageSession) Eval(ctx context.Context, expr string, out any) error {
	var resp struct {
		Result struct {
			Type        string          `json:"type"`
			Subtype     string          `json:"subtype"`
			Value       json.RawMessage `json:"value"`
			Description string          `json:"description"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	err := s.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"awaitPromise":  true,
		"returnByValue": true,
		"userGesture":   true,
	}, &resp)
	if err != nil {
		return err
	}
	if resp.ExceptionDetails != nil {
		msg := resp.ExceptionDetails.Text
		if resp.ExceptionDetails.Exception != nil && resp.ExceptionDetails.Exception.Description != "" {
			msg = resp.ExceptionDetails.Exception.Description
		}
		return Errorf("page_eval_error", "Erro JavaScript na página: %s", strings.TrimSpace(msg))
	}
	if out != nil && len(resp.Result.Value) > 0 && string(resp.Result.Value) != "undefined" {
		if err := json.Unmarshal(resp.Result.Value, out); err != nil {
			return fmt.Errorf("eval decode: %w", err)
		}
	}
	return nil
}

// CallJS runs a JavaScript function expression with JSON-encoded positional arguments.
func (s *PageSession) CallJS(ctx context.Context, fnExpr string, args []any, out any) error {
	rawArgs, err := json.Marshal(args)
	if err != nil {
		return err
	}
	expr := fmt.Sprintf("(%s)(...%s)", fnExpr, string(rawArgs))
	return s.Eval(ctx, expr, out)
}

// Navigate navigates this tab to targetURL and waits until document readiness settles.
func (s *PageSession) Navigate(ctx context.Context, targetURL string) error {
	events, cancel := s.Subscribe("Page.loadEventFired", false)
	defer cancel()

	var nav struct {
		ErrorText string `json:"errorText"`
	}
	if err := s.Call(ctx, "Page.navigate", map[string]any{"url": targetURL}, &nav); err != nil {
		return err
	}
	if nav.ErrorText != "" {
		return Errorf("navigation_failed", "Falha ao navegar para %s: %s", targetURL, nav.ErrorText)
	}

	select {
	case <-events:
	case <-time.After(12 * time.Second):
	case <-ctx.Done():
		return ctx.Err()
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var ready string
		if err := s.Eval(ctx, "document.readyState", &ready); err == nil && (ready == "complete" || ready == "interactive") {
			return nil
		}
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

// MainFrameID returns the top-level Page frameId for download origin matching.
func (s *PageSession) MainFrameID(ctx context.Context) (string, error) {
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := s.Call(ctx, "Page.getFrameTree", nil, &tree); err != nil {
		return "", err
	}
	return tree.FrameTree.Frame.ID, nil
}

// ClickPoint dispatches a real left mouse click at viewport coordinates (x, y).
func (s *PageSession) ClickPoint(ctx context.Context, x, y float64) error {
	if err := s.Call(ctx, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseMoved", "x": x, "y": y,
	}, nil); err != nil {
		return err
	}
	if err := s.Call(ctx, "Input.dispatchMouseEvent", map[string]any{
		"type": "mousePressed", "x": x, "y": y, "button": "left", "clickCount": 1,
	}, nil); err != nil {
		return err
	}
	return s.Call(ctx, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseReleased", "x": x, "y": y, "button": "left", "clickCount": 1,
	}, nil)
}

// PressKey sends keyDown and keyUp events with modifiers bitmask (Ctrl=2 on Windows/Linux).
func (s *PageSession) PressKey(ctx context.Context, key, code string, keyCode, modifiers int) error {
	base := map[string]any{
		"key":                   key,
		"code":                  code,
		"windowsVirtualKeyCode": keyCode,
		"nativeVirtualKeyCode":  keyCode,
		"modifiers":             modifiers,
	}
	down := cloneMap(base)
	down["type"] = "keyDown"
	if err := s.Call(ctx, "Input.dispatchKeyEvent", down, nil); err != nil {
		return err
	}
	up := cloneMap(base)
	up["type"] = "keyUp"
	return s.Call(ctx, "Input.dispatchKeyEvent", up, nil)
}

// InsertText injects text into the currently focused editable DOM element via CDP.
func (s *PageSession) InsertText(ctx context.Context, text string) error {
	return s.Call(ctx, "Input.insertText", map[string]any{"text": text}, nil)
}

// UploadFilesViaChooser intercepts the native file picker while running triggerExpr, then binds filePaths.
func (s *PageSession) UploadFilesViaChooser(ctx context.Context, triggerExpr string, filePaths []string) error {
	if err := s.Call(ctx, "Page.setInterceptFileChooserDialog", map[string]any{"enabled": true}, nil); err != nil {
		return err
	}
	defer func() {
		bg, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.Call(bg, "Page.setInterceptFileChooserDialog", map[string]any{"enabled": false}, nil)
	}()

	events, cancel := s.Subscribe("Page.fileChooserOpened", false)
	defer cancel()

	var triggered bool
	if err := s.Eval(ctx, triggerExpr, &triggered); err != nil {
		return err
	}
	if !triggered {
		return Errorf("upload_trigger_missing", "Não foi possível abrir o seletor de upload no Flow.")
	}

	var opened struct {
		BackendNodeID int `json:"backendNodeId"`
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case ev := <-events:
		if err := json.Unmarshal(ev.Params, &opened); err != nil {
			return err
		}
	case <-timer.C:
		return Errorf("upload_chooser_timeout", "O seletor de arquivos do Chrome não abriu em 15s.")
	case <-ctx.Done():
		return ctx.Err()
	}

	if opened.BackendNodeID <= 0 {
		return Errorf("upload_chooser_missing_node", "O Chrome não informou o elemento de entrada para upload.")
	}
	return s.Call(ctx, "DOM.setFileInputFiles", map[string]any{
		"files":         filePaths,
		"backendNodeId": opened.BackendNodeID,
	}, nil)
}

// EnsureBrowserRendering restores a minimized Chrome window and checks requestAnimationFrame renders frames.
func (s *PageSession) EnsureBrowserRendering(ctx context.Context) error {
	var win struct {
		WindowID int `json:"windowId"`
		Bounds   struct {
			WindowState string `json:"windowState"`
		} `json:"bounds"`
	}
	if err := s.client.Call(ctx, "", "Browser.getWindowForTarget", map[string]any{"targetId": s.targetID}, &win); err == nil {
		if win.Bounds.WindowState == "minimized" {
			_ = s.client.Call(ctx, "", "Browser.setWindowBounds", map[string]any{
				"windowId": win.WindowID,
				"bounds":   map[string]any{"windowState": "normal"},
			}, nil)
		}
	}
	_ = s.client.Call(ctx, "", "Target.activateTarget", map[string]any{"targetId": s.targetID}, nil)

	var visible bool
	err := s.Eval(ctx, `new Promise((resolve) => {
		if (document.visibilityState !== "visible") { resolve(false); return; }
		const timer = setTimeout(() => resolve(false), 1500);
		requestAnimationFrame(() => requestAnimationFrame(() => { clearTimeout(timer); resolve(true); }));
	})`, &visible)
	if err != nil {
		return err
	}
	if !visible {
		return Errorf("browser_not_rendering", "O navegador dedicado está oculto ou não renderiza quadros. Deixe a janela do Chrome visível na tela.")
	}
	return nil
}

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
