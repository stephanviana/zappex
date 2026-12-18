package flowexec

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/security"
)

type storedConnection struct {
	Base     string `json:"base"`
	ClientID string `json:"clientId"`
}

// ExecutorAPI signs and performs local HTTP API calls for the native Go worker and pairing controls.
type ExecutorAPI struct {
	home     string
	baseURL  string
	host     string
	clientID string
	identity *ExecutorIdentity
	httpCli  *http.Client
}

// ExecutorAPIError reports HTTP rejection from the local server.
type ExecutorAPIError struct {
	Status  int
	Code    string
	Message string
}

func (e *ExecutorAPIError) Error() string { return e.Message }

// OpenExecutorAPI opens identity & stored executor connection for apiBase (default http://127.0.0.1:4319).
func OpenExecutorAPI(home, apiBase string) (*ExecutorAPI, error) {
	if strings.TrimSpace(apiBase) == "" {
		apiBase = strings.TrimSpace(os.Getenv("FLASHFLOW_API_URL"))
	}
	if apiBase == "" {
		apiBase = "http://127.0.0.1:4319"
	}
	u, err := url.Parse(apiBase)
	if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, NewExecutionError("executor_api_invalid", "Use apenas a API HTTP local, sem credenciais ou caminhos adicionais.", true, false)
	}
	origin := u.Scheme + "://" + u.Host

	id, err := LoadOrCreateIdentity(home)
	if err != nil {
		return nil, err
	}
	api := &ExecutorAPI{
		home:     home,
		baseURL:  origin,
		host:     u.Host,
		identity: id,
		httpCli: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}

	connPath := filepath.Join(home, "executor-connection.json")
	if raw, err := os.ReadFile(connPath); err == nil {
		var st storedConnection
		if json.Unmarshal(raw, &st) != nil || st.Base == "" || st.ClientID == "" {
			return nil, NewExecutionError("executor_connection_invalid", "A conexão local salva é inválida. Confira o estado do executor.", true, false)
		}
		if st.Base == origin {
			api.clientID = st.ClientID
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return api, nil
}

// BaseURL returns the normalized loopback HTTP origin (e.g. http://127.0.0.1:4319).
func (a *ExecutorAPI) BaseURL() string { return a.baseURL }

// Host returns the URL host:port bound into signatures and WebSocket Origin headers.
func (a *ExecutorAPI) Host() string { return a.host }

// ClientID returns the paired clientId or returns a clear pairing-required error.
func (a *ExecutorAPI) ClientID() (string, error) {
	if a.clientID == "" {
		return "", NewExecutionError("executor_not_paired", "Use flashflow_browser_pair e confirme a conexão em /connect.", true, false)
	}
	return a.clientID, nil
}

// Pair starts an ECDSA P-256 pairing request with the local API and saves executor-connection.json.
func (a *ExecutorAPI) Pair(ctx context.Context) (security.PairingReceipt, error) {
	var receipt security.PairingReceipt
	err := a.rawJSON(ctx, http.MethodPost, "/api/pairing", map[string]any{"publicKey": a.identity.PublicKey}, nil, &receipt)
	if err != nil {
		return security.PairingReceipt{}, err
	}
	raw, err := json.MarshalIndent(storedConnection{Base: a.baseURL, ClientID: receipt.ClientID}, "", "  ")
	if err != nil {
		return security.PairingReceipt{}, err
	}
	tmp, err := os.CreateTemp(a.home, ".connection-*.tmp")
	if err != nil {
		return security.PairingReceipt{}, err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return security.PairingReceipt{}, err
	}
	_ = tmp.Chmod(0o600)
	if err := tmp.Close(); err != nil {
		return security.PairingReceipt{}, err
	}
	if err := os.Rename(tmpName, filepath.Join(a.home, "executor-connection.json")); err != nil {
		return security.PairingReceipt{}, err
	}
	cleanup = false
	a.clientID = receipt.ClientID
	return receipt, nil
}

// IssueProof requests a single-use challenge and computes its ECDSA P-256 signature.
func (a *ExecutorAPI) IssueProof(ctx context.Context, method, target string, rawBody []byte) (security.Challenge, string, error) {
	clientID, err := a.ClientID()
	if err != nil {
		return security.Challenge{}, "", err
	}
	digest := security.BodyDigest(rawBody)
	var ch security.Challenge
	err = a.rawJSON(ctx, http.MethodPost, "/api/challenges", map[string]any{
		"clientId":   clientID,
		"method":     method,
		"target":     target,
		"bodyDigest": digest,
	}, nil, &ch)
	if err != nil {
		return security.Challenge{}, "", err
	}
	if ch.ClientID != clientID || ch.Method != method || ch.Target != target || ch.BodyDigest != digest || ch.Authority != a.host {
		return security.Challenge{}, "", NewExecutionError("executor_challenge_invalid", "A prova recebida não corresponde à operação local.", true, false)
	}
	sigPayload, err := security.SignaturePayload(ch)
	if err != nil {
		return security.Challenge{}, "", err
	}
	sig, err := a.identity.SignIEEEP1363(sigPayload)
	if err != nil {
		return security.Challenge{}, "", err
	}
	return ch, sig, nil
}

// CallSigned performs a challenge-authenticated HTTP API call to target and decodes response JSON into out.
func (a *ExecutorAPI) CallSigned(ctx context.Context, method, target string, payload any, out any) error {
	clientID, err := a.ClientID()
	if err != nil {
		return err
	}
	var bodyBytes []byte
	if payload != nil {
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	ch, sig, err := a.IssueProof(ctx, method, target, bodyBytes)
	if err != nil {
		return err
	}
	headers := map[string]string{
		"X-Flow-Client":    clientID,
		"X-Flow-Challenge": ch.ChallengeID,
		"X-Flow-Signature": sig,
	}
	return a.rawBytes(ctx, method, target, bodyBytes, headers, out)
}

func (a *ExecutorAPI) rawJSON(ctx context.Context, method, target string, payload any, headers map[string]string, out any) error {
	var bodyBytes []byte
	if payload != nil {
		var err error
		bodyBytes, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	return a.rawBytes(ctx, method, target, bodyBytes, headers, out)
}

func (a *ExecutorAPI) rawBytes(ctx context.Context, method, target string, bodyBytes []byte, headers map[string]string, out any) error {
	var bodyReader io.Reader
	if len(bodyBytes) > 0 && method == http.MethodPost {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+target, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("X-Flow-Executor", security.BrowserExecutorID)
	if len(bodyBytes) > 0 && method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := a.httpCli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	limit := int64(4 << 20)
	if target == "/api/materials" {
		// A referência é enviada em base64 com metadados JSON.
		limit = int64(base64.StdEncoding.EncodedLen(int(materials.MaterialLimit))) + (64 << 10)
	}
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(respBytes)) > limit {
		return errors.New("Resposta da API do executor excedeu o limite permitido.")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		code := "executor_api_failed"
		if resp.StatusCode == http.StatusForbidden {
			code = "executor_revoked"
		} else if resp.StatusCode == http.StatusUnauthorized {
			code = "executor_unauthorized"
		}
		return &ExecutorAPIError{
			Status:  resp.StatusCode,
			Code:    code,
			Message: fmt.Sprintf("A API local recusou a operação (HTTP %d). Confira a conexão e as autorizações no painel.", resp.StatusCode),
		}
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}
