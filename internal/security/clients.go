package security

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"

	"github.com/google/uuid"
)

const (
	// BrowserExecutorID identifies the native Playwright/Chrome executor client.
	BrowserExecutorID = "flow-browser"
	// BrowserProtocolVersion is the current protocol version negotiated over /ws.
	BrowserProtocolVersion = 10
	// PairingTTLMs is how long a pairing code stays pending before expiry.
	PairingTTLMs int64 = 120_000
	// MaxPendingPairings bounds unapproved pending pairing requests.
	MaxPendingPairings = 20
)

var (
	extensionIDPattern = regexp.MustCompile(`^[a-p]{32}$`)
	coordBase64Pattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

// PublicKey represents an ECDSA P-256 JWK coordinate pair.
type PublicKey struct {
	KTY string `json:"kty"`
	CRV string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// Client records a paired extension or native flow-browser executor.
type Client struct {
	ID           string    `json:"id"`
	ExtensionID  string    `json:"extensionId"`
	PublicKey    PublicKey `json:"publicKey"`
	Fingerprint  string    `json:"fingerprint"`
	AuthorizedAt *int64    `json:"authorizedAt"`
	RevokedAt    *int64    `json:"revokedAt"`
}

// PairingReceipt is returned to a client after calling /api/pair/request.
type PairingReceipt struct {
	RequestID string `json:"requestId"`
	ClientID  string `json:"clientId"`
	Code      string `json:"code"`
	ExpiresAt int64  `json:"expiresAt"`
}

// PairingRequest summarizes a pending pairing approval shown in management UI.
type PairingRequest struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	ExtensionID string `json:"extensionId"`
	Fingerprint string `json:"fingerprint"`
	Code        string `json:"code"`
	ExpiresAt   int64  `json:"expiresAt"`
	State       string `json:"state"`
}

// StatusSnapshot holds authorized/revoked clients and pending pairing requests.
type StatusSnapshot struct {
	Clients         []Client         `json:"clients"`
	PairingRequests []PairingRequest `json:"pairingRequests"`
}

// ClientStore reads and mutates paired clients and pairing requests in SQLite.
type ClientStore struct {
	db *sql.DB
}

// NewClientStore constructs a ClientStore bound to the opened SQLite database.
func NewClientStore(database *sql.DB) *ClientStore {
	return &ClientStore{db: database}
}

// ValidateExtensionID validates either flow-browser or a 32-char Chrome extension ID.
func ValidateExtensionID(extensionID string) error {
	if extensionID == BrowserExecutorID || extensionIDPattern.MatchString(extensionID) {
		return nil
	}
	return BadRequest("Identidade de executor ou extensão inválida.")
}

// Validate validates the P-256 JWK fields and verifies the point lies on P-256.
func (k PublicKey) Validate() (*ecdh.PublicKey, error) {
	if k.KTY != "EC" || k.CRV != "P-256" || !coordBase64Pattern.MatchString(k.X) || !coordBase64Pattern.MatchString(k.Y) {
		return nil, BadRequest("Chave pública P-256 inválida.")
	}
	xb, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || len(xb) != 32 {
		return nil, BadRequest("Coordenada X da chave pública inválida.")
	}
	yb, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil || len(yb) != 32 {
		return nil, BadRequest("Coordenada Y da chave pública inválida.")
	}
	uncompressed := make([]byte, 65)
	uncompressed[0] = 0x04
	copy(uncompressed[1:33], xb)
	copy(uncompressed[33:65], yb)
	parsed, err := ecdh.P256().NewPublicKey(uncompressed)
	if err != nil {
		return nil, BadRequest("Ponto fora da curva P-256.")
	}
	return parsed, nil
}

// Fingerprint computes the canonical Node-compatible SHA-256 hex digest of [x, y].
func (k PublicKey) FingerprintDigest() (string, error) {
	if _, err := k.Validate(); err != nil {
		return "", err
	}
	encoded, err := marshalCompact([]string{k.X, k.Y})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// StartPairing registers (or reuses) a client identity and creates a pending 6-digit code.
func (s *ClientStore) StartPairing(ctx context.Context, extensionID string, pk PublicKey, nowMs int64) (PairingReceipt, error) {
	if err := ValidateExtensionID(extensionID); err != nil {
		return PairingReceipt{}, err
	}
	fingerprint, err := pk.FingerprintDigest()
	if err != nil {
		return PairingReceipt{}, err
	}
	pkJSON, err := marshalCompact(pk)
	if err != nil {
		return PairingReceipt{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PairingReceipt{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		`UPDATE pairing_requests SET state='cancelled' WHERE state='pending' AND expires_at<=?`,
		nowMs,
	); err != nil {
		return PairingReceipt{}, err
	}
	var pendingCount int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pairing_requests WHERE state='pending' AND expires_at>?`,
		nowMs,
	).Scan(&pendingCount); err != nil {
		return PairingReceipt{}, err
	}
	if pendingCount >= MaxPendingPairings {
		return PairingReceipt{}, TooManyRequests("Too many pending requests")
	}

	var clientID string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM clients WHERE extension_id=? AND fingerprint=?`,
		extensionID, fingerprint,
	).Scan(&clientID)
	if errors.Is(err, sql.ErrNoRows) {
		clientID = uuid.NewString()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO clients (id, extension_id, public_key, fingerprint) VALUES (?, ?, ?, ?)`,
			clientID, extensionID, string(pkJSON), fingerprint,
		); err != nil {
			return PairingReceipt{}, err
		}
	} else if err != nil {
		return PairingReceipt{}, err
	}

	codeInt, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return PairingReceipt{}, err
	}
	code := fmt.Sprintf("%06d", codeInt.Int64())
	requestID := uuid.NewString()
	expiresAt := nowMs + PairingTTLMs
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO pairing_requests (id, client_id, code, expires_at, state) VALUES (?, ?, ?, ?, 'pending')`,
		requestID, clientID, code, expiresAt,
	); err != nil {
		return PairingReceipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return PairingReceipt{}, err
	}
	return PairingReceipt{
		RequestID: requestID,
		ClientID:  clientID,
		Code:      code,
		ExpiresAt: expiresAt,
	}, nil
}

// ApprovePairing validates the pairing request and 6-digit code and marks the client authorized.
func (s *ClientStore) ApprovePairing(ctx context.Context, requestID, code string, nowMs int64) (Client, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Client{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var clientID, storedCode, state string
	var expiresAt int64
	err = tx.QueryRowContext(ctx,
		`SELECT client_id, code, expires_at, state FROM pairing_requests WHERE id=?`,
		requestID,
	).Scan(&clientID, &storedCode, &expiresAt, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, NotFound("Solicitação de pareamento não encontrada.")
	}
	if err != nil {
		return Client{}, err
	}
	if state != "pending" {
		return Client{}, Conflict("Solicitação de pareamento já finalizada.")
	}
	if expiresAt <= nowMs {
		_, _ = tx.ExecContext(ctx, `UPDATE pairing_requests SET state='cancelled' WHERE id=?`, requestID)
		_ = tx.Commit()
		return Client{}, Conflict("Código de pareamento expirado.")
	}
	if storedCode != code {
		return Client{}, BadRequest("Código de pareamento incorreto.")
	}

	if _, err := tx.ExecContext(ctx, `UPDATE pairing_requests SET state='approved' WHERE id=?`, requestID); err != nil {
		return Client{}, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE clients SET authorized_at=?, revoked_at=NULL WHERE id=?`,
		nowMs, clientID,
	); err != nil {
		return Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return Client{}, err
	}
	return s.Find(ctx, clientID)
}

// CancelPairing cancels a pending pairing request explicitly.
func (s *ClientStore) CancelPairing(ctx context.Context, requestID string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE pairing_requests SET state='cancelled' WHERE id=? AND state='pending'`,
		requestID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return NotFound("Solicitação pendente não encontrada.")
	}
	return nil
}

// RevokeClient revokes an authorized client and removes its unused challenges.
func (s *ClientStore) RevokeClient(ctx context.Context, clientID string, nowMs int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE clients SET revoked_at=? WHERE id=? AND revoked_at IS NULL`,
		nowMs, clientID,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM clients WHERE id=?`, clientID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return NotFound("Cliente não encontrado.")
		}
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM challenges WHERE client_id=?`, clientID); err != nil {
		return err
	}
	return tx.Commit()
}

// Find returns a client record by UUID regardless of authorization state.
func (s *ClientStore) Find(ctx context.Context, clientID string) (Client, error) {
	var rawPK string
	var client Client
	var authorizedAt, revokedAt sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT id, extension_id, public_key, fingerprint, authorized_at, revoked_at FROM clients WHERE id=?`,
		clientID,
	).Scan(&client.ID, &client.ExtensionID, &rawPK, &client.Fingerprint, &authorizedAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, NotFound("Cliente não encontrado.")
	}
	if err != nil {
		return Client{}, err
	}
	if err := json.Unmarshal([]byte(rawPK), &client.PublicKey); err != nil {
		return Client{}, err
	}
	if authorizedAt.Valid {
		v := authorizedAt.Int64
		client.AuthorizedAt = &v
	}
	if revokedAt.Valid {
		v := revokedAt.Int64
		client.RevokedAt = &v
	}
	return client, nil
}

// Authorized ensures a client exists, matches extensionID, is authorized, and is not revoked.
func (s *ClientStore) Authorized(ctx context.Context, clientID, extensionID string) (Client, error) {
	client, err := s.Find(ctx, clientID)
	if err != nil {
		if coded, ok := AsCodedError(err); ok && coded.Status == 404 {
			return Client{}, Forbidden("Cliente não autorizado.")
		}
		return Client{}, err
	}
	if client.ExtensionID != extensionID || client.AuthorizedAt == nil || client.RevokedAt != nil {
		return Client{}, Forbidden("Cliente não autorizado.")
	}
	return client, nil
}

// Status returns all clients and currently active pending pairing requests.
func (s *ClientStore) Status(ctx context.Context, nowMs int64) (StatusSnapshot, error) {
	_, _ = s.db.ExecContext(ctx,
		`UPDATE pairing_requests SET state='cancelled' WHERE state='pending' AND expires_at<=?`,
		nowMs,
	)
	clientRows, err := s.db.QueryContext(ctx,
		`SELECT id, extension_id, public_key, fingerprint, authorized_at, revoked_at FROM clients ORDER BY COALESCE(authorized_at, 0) DESC, id ASC`,
	)
	if err != nil {
		return StatusSnapshot{}, err
	}
	defer clientRows.Close()

	clients := []Client{}
	for clientRows.Next() {
		var rawPK string
		var c Client
		var authAt, revAt sql.NullInt64
		if err := clientRows.Scan(&c.ID, &c.ExtensionID, &rawPK, &c.Fingerprint, &authAt, &revAt); err != nil {
			return StatusSnapshot{}, err
		}
		if err := json.Unmarshal([]byte(rawPK), &c.PublicKey); err != nil {
			return StatusSnapshot{}, err
		}
		if authAt.Valid {
			v := authAt.Int64
			c.AuthorizedAt = &v
		}
		if revAt.Valid {
			v := revAt.Int64
			c.RevokedAt = &v
		}
		clients = append(clients, c)
	}
	if err := clientRows.Err(); err != nil {
		return StatusSnapshot{}, err
	}

	reqRows, err := s.db.QueryContext(ctx,
		`SELECT p.id, p.client_id, c.extension_id, c.fingerprint, p.code, p.expires_at, p.state
		 FROM pairing_requests p JOIN clients c ON c.id=p.client_id
		 WHERE p.state='pending' AND p.expires_at>?
		 ORDER BY p.expires_at ASC`,
		nowMs,
	)
	if err != nil {
		return StatusSnapshot{}, err
	}
	defer reqRows.Close()

	requests := []PairingRequest{}
	for reqRows.Next() {
		var r PairingRequest
		if err := reqRows.Scan(&r.ID, &r.ClientID, &r.ExtensionID, &r.Fingerprint, &r.Code, &r.ExpiresAt, &r.State); err != nil {
			return StatusSnapshot{}, err
		}
		requests = append(requests, r)
	}
	if err := reqRows.Err(); err != nil {
		return StatusSnapshot{}, err
	}
	return StatusSnapshot{Clients: clients, PairingRequests: requests}, nil
}

func marshalCompact(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	raw := buf.Bytes()
	return bytes.TrimSuffix(raw, []byte("\n")), nil
}
