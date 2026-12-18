package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
)

// CDPEvent represents an asynchronous protocol notification from Chrome DevTools.
type CDPEvent struct {
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
}

// TargetInfo summarizes one Chrome DevTools target returned by Target.getTargets.
type TargetInfo struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Attached bool   `json:"attached"`
}

type cdpRequest struct {
	ID        int64  `json:"id"`
	SessionID string `json:"sessionId,omitempty"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
}

type cdpIncoming struct {
	ID        int64           `json:"id,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type eventSub struct {
	sessionID    string
	anySession   bool
	methodPrefix string
	ch           chan CDPEvent
}

// Client manages a multiplexed WebSocket CDP connection to Chrome.
type Client struct {
	conn      *websocket.Conn
	nextID    atomic.Int64
	nextSubID atomic.Uint64

	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[int64]chan cdpIncoming

	subMu sync.Mutex
	subs  map[uint64]eventSub

	done      chan struct{}
	closeOnce sync.Once
}

// DialCDP opens a CDP WebSocket connection and starts the async read dispatcher.
func DialCDP(ctx context.Context, wsURL string) (*Client, error) {
	u, err := url.Parse(wsURL)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		return nil, Errorf("invalid_cdp_url", "URL CDP inválida ou não local: %s", wsURL)
	}
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(64 * 1024 * 1024)
	c := &Client{
		conn:    conn,
		pending: make(map[int64]chan cdpIncoming),
		subs:    make(map[uint64]eventSub),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// Close shuts down the underlying CDP WebSocket and releases pending waiters.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.done)
		err = c.conn.Close(websocket.StatusNormalClosure, "done")
		c.failPending()
	})
	return err
}

func (c *Client) readLoop() {
	defer func() { _ = c.Close() }()
	for {
		_, data, err := c.conn.Read(context.Background())
		if err != nil {
			return
		}
		var msg cdpIncoming
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		if msg.ID > 0 {
			c.pendingMu.Lock()
			ch := c.pending[msg.ID]
			delete(c.pending, msg.ID)
			c.pendingMu.Unlock()
			if ch != nil {
				ch <- msg
			}
			continue
		}
		if msg.Method != "" {
			c.dispatchEvent(CDPEvent{
				SessionID: msg.SessionID,
				Method:    msg.Method,
				Params:    msg.Params,
			})
		}
	}
}

func (c *Client) dispatchEvent(ev CDPEvent) {
	c.subMu.Lock()
	defer c.subMu.Unlock()
	for _, sub := range c.subs {
		if !sub.anySession && sub.sessionID != ev.SessionID && ev.SessionID != "" {
			continue
		}
		if sub.methodPrefix != "" && !strings.HasPrefix(ev.Method, sub.methodPrefix) {
			continue
		}
		select {
		case sub.ch <- ev:
		default:
		}
	}
}

func (c *Client) failPending() {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	for id, ch := range c.pending {
		delete(c.pending, id)
		close(ch)
	}
}

// Call executes a single CDP RPC request and decodes the response into out if non-nil.
func (c *Client) Call(ctx context.Context, sessionID, method string, params any, out any) error {
	id := c.nextID.Add(1)
	raw, err := json.Marshal(cdpRequest{
		ID:        id,
		SessionID: sessionID,
		Method:    method,
		Params:    params,
	})
	if err != nil {
		return err
	}

	replyCh := make(chan cdpIncoming, 1)
	c.pendingMu.Lock()
	select {
	case <-c.done:
		c.pendingMu.Unlock()
		return Errorf("browser_disconnected", "Conexão CDP encerrada antes de enviar %s.", method)
	default:
		c.pending[id] = replyCh
		c.pendingMu.Unlock()
	}

	c.writeMu.Lock()
	wErr := c.conn.Write(ctx, websocket.MessageText, raw)
	c.writeMu.Unlock()
	if wErr != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return wErr
	}

	select {
	case msg, ok := <-replyCh:
		if !ok {
			return Errorf("browser_disconnected", "Conexão CDP caiu aguardando resposta de %s.", method)
		}
		if msg.Error != nil {
			return Errorf("cdp_error", "CDP %s falhou (%d): %s", method, msg.Error.Code, msg.Error.Message)
		}
		if out != nil && len(msg.Result) > 0 {
			if err := json.Unmarshal(msg.Result, out); err != nil {
				return fmt.Errorf("cdp %s decode: %w", method, err)
			}
		}
		return nil
	case <-c.done:
		return Errorf("browser_disconnected", "Conexão CDP fechada.")
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return ctx.Err()
	}
}

// Subscribe listens for asynchronous CDP events matching sessionID and methodPrefix.
func (c *Client) Subscribe(sessionID, methodPrefix string, includeBrowserEvents bool) (<-chan CDPEvent, func()) {
	subID := c.nextSubID.Add(1)
	ch := make(chan CDPEvent, 256)
	c.subMu.Lock()
	c.subs[subID] = eventSub{
		sessionID:    sessionID,
		anySession:   sessionID == "" || includeBrowserEvents,
		methodPrefix: methodPrefix,
		ch:           ch,
	}
	c.subMu.Unlock()
	return ch, func() {
		c.subMu.Lock()
		delete(c.subs, subID)
		c.subMu.Unlock()
	}
}

// GetTargets lists all active Chrome DevTools targets.
func (c *Client) GetTargets(ctx context.Context) ([]TargetInfo, error) {
	var res struct {
		TargetInfos []TargetInfo `json:"targetInfos"`
	}
	if err := c.Call(ctx, "", "Target.getTargets", nil, &res); err != nil {
		return nil, err
	}
	return res.TargetInfos, nil
}

// SelectOrOpenFlowPage finds the preferred Google Flow tab (or accounts login tab / creates one if empty) and attaches.
func (c *Client) SelectOrOpenFlowPage(ctx context.Context, projectID string) (*PageSession, TargetInfo, error) {
	targets, err := c.GetTargets(ctx)
	if err != nil {
		return nil, TargetInfo{}, err
	}
	chosen, ok := pickFlowTarget(targets, projectID)
	if !ok {
		return nil, TargetInfo{}, Errorf("flow_tab_missing", "Mantenha uma única aba do Flow no Chrome dedicado.")
	}
	count := 0
	for _, target := range targets {
		if target.Type == "page" && (exactOrigin(target.URL, FlowOrigin) || exactOrigin(target.URL, AccountsOrigin)) {
			count++
		}
	}
	if count != 1 {
		return nil, TargetInfo{}, Errorf("ambiguous_tabs", "Mantenha uma única aba do Flow no Chrome dedicado.")
	}

	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.Call(ctx, "", "Target.attachToTarget", map[string]any{
		"targetId": chosen.TargetID,
		"flatten":  true,
	}, &attached); err != nil {
		return nil, TargetInfo{}, err
	}
	sess := &PageSession{
		client:    c,
		targetID:  chosen.TargetID,
		sessionID: attached.SessionID,
	}
	if err := sess.EnableDomains(ctx); err != nil {
		return nil, TargetInfo{}, err
	}
	return sess, chosen, nil
}

func pickFlowTarget(targets []TargetInfo, projectID string) (TargetInfo, bool) {
	pages := make([]TargetInfo, 0, len(targets))
	for _, t := range targets {
		if t.Type == "page" {
			pages = append(pages, t)
		}
	}
	if projectID != "" {
		suffix := "/project/" + projectID
		for _, p := range pages {
			if exactOrigin(p.URL, FlowOrigin) && strings.Contains(p.URL, suffix) {
				return p, true
			}
		}
	}
	for _, p := range pages {
		if exactOrigin(p.URL, FlowOrigin) {
			return p, true
		}
	}
	if projectID == "" {
		for _, p := range pages {
			if exactOrigin(p.URL, AccountsOrigin) {
				return p, true
			}
		}
	}
	return TargetInfo{}, false
}

// IsDisconnectedError reports whether an error reflects a closed CDP transport.
func IsDisconnectedError(err error) bool {
	return IsCode(err, "browser_disconnected") || errors.Is(err, websocket.CloseError{})
}

func exactOrigin(raw, origin string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme+"://"+parsed.Host == origin
}
