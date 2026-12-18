package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/security"
)

// AgentClient calls the local Go orchestrator /manage/* API using session cookies.
type AgentClient struct {
	baseURL string
	httpC   *http.Client

	mu        sync.Mutex
	cookie    string
	expiresAt time.Time
}

// NewAgentClient constructs a client bound strictly to a loopback HTTP base URL.
func NewAgentClient(base string) (*AgentClient, error) {
	if strings.TrimSpace(base) == "" {
		base = "http://127.0.0.1:4319"
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, errors.New("Use uma URL HTTP local válida para o servidor.")
	}
	host := u.Hostname()
	if u.Scheme != "http" || (host != "127.0.0.1" && host != "localhost") ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("Use a API HTTP local sem credenciais ou caminhos adicionais.")
	}
	origin := u.Scheme + "://" + u.Host
	return &AgentClient{
		baseURL: origin,
		httpC: &http.Client{
			Timeout: 120 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// EnsureSession opens or renews the local flow_session cookie via GET /orders.
func (c *AgentClient) EnsureSession(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.cookie != "" && time.Now().Before(c.expiresAt) {
		cookie := c.cookie
		c.mu.Unlock()
		return cookie, nil
	}
	c.mu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var resp *http.Response
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		req, rErr := http.NewRequestWithContext(reqCtx, http.MethodGet, c.baseURL+"/orders", nil)
		if rErr != nil {
			return "", rErr
		}
		resp, err = c.httpC.Do(req)
		if err == nil {
			break
		}
	}
	if err != nil {
		return "", fmt.Errorf("não foi possível iniciar a sessão local: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	var cookieStr string
	for _, ck := range resp.Cookies() {
		if ck.Name == "flow_session" {
			cookieStr = ck.Name + "=" + ck.Value
			break
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || cookieStr == "" {
		return "", errors.New("não foi possível iniciar a sessão local")
	}

	c.mu.Lock()
	c.cookie = cookieStr
	c.expiresAt = time.Now().Add(25 * time.Minute)
	c.mu.Unlock()
	return cookieStr, nil
}

// GetJSON executes GET /manage/... and decodes JSON into dst (when dst != nil).
func (c *AgentClient) GetJSON(ctx context.Context, path string, dst any) error {
	raw, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// PostJSON executes POST /manage/... with JSON payload and decodes response into dst.
func (c *AgentClient) PostJSON(ctx context.Context, path string, body any, dst any) error {
	raw, err := c.do(ctx, http.MethodPost, path, body)
	if err != nil {
		return err
	}
	if dst == nil {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

// GetBytes fetches raw binary content from a /manage/... endpoint.
func (c *AgentClient) GetBytes(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

// RequireContract verifies /manage/agent/capabilities matches library.PreparationContract.
func (c *AgentClient) RequireContract(ctx context.Context) error {
	var caps struct {
		Contract string `json:"contract"`
	}
	if err := c.GetJSON(ctx, "/manage/agent/capabilities", &caps); err != nil {
		return fmt.Errorf("o servidor não forneceu o contrato de preparação: %w", err)
	}
	if caps.Contract != library.PreparationContract {
		return fmt.Errorf("contrato incompatível: cliente %s; servidor %s. Atualize a aplicação", library.PreparationContract, caps.Contract)
	}
	return nil
}

// SelectAuthorizedClient selects either explicit clientID or the unique authorized flow-browser client.
func (c *AgentClient) SelectAuthorizedClient(ctx context.Context, requestedID string) (string, error) {
	var status struct {
		Clients []security.Client `json:"clients"`
	}
	if err := c.GetJSON(ctx, "/manage/status", &status); err != nil {
		return "", err
	}
	var eligible []security.Client
	for _, cl := range status.Clients {
		if cl.AuthorizedAt != nil && cl.RevokedAt == nil && cl.ExtensionID == security.BrowserExecutorID {
			eligible = append(eligible, cl)
		}
	}
	if requestedID != "" {
		for _, cl := range eligible {
			if cl.ID == requestedID {
				return cl.ID, nil
			}
		}
		return "", errors.New("o clientId informado não está conectado/autorizado")
	}
	if len(eligible) == 1 {
		return eligible[0].ID, nil
	}
	return "", errors.New("conecte um executor autorizado ou escolha seu clientId quando houver várias conexões")
}

func (c *AgentClient) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	if !strings.HasPrefix(path, "/manage/") || strings.Contains(path, "..") || strings.Contains(path, "#") {
		return nil, errors.New("caminho de gestão inválido")
	}
	cookie, err := c.EnsureSession(ctx)
	if err != nil {
		return nil, err
	}

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Origin", c.baseURL)
	req.Header.Set("X-Flow-Management", "1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpC.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		// Force session reopen once if cookie expired.
		c.mu.Lock()
		c.cookie = ""
		c.mu.Unlock()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = "Operação recusada."
		}
		return nil, fmt.Errorf("%s (HTTP %d)", msg, resp.StatusCode)
	}
	return raw, nil
}
