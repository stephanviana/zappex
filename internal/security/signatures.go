package security

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"regexp"

	"github.com/google/uuid"
)

const (
	// ChallengeTTLMs limits how long an issued authentication challenge stays valid.
	ChallengeTTLMs int64 = 60_000
	// MaxActiveChallenges caps unexpired challenges per client or globally.
	MaxActiveChallenges = 100
)

var (
	signaturePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{86}$`)
	digestPattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// Challenge stores the canonical challenge bound to a single HTTP or WebSocket request.
type Challenge struct {
	ClientID    string `json:"clientId"`
	ChallengeID string `json:"challengeId"`
	Nonce       string `json:"nonce"`
	Method      string `json:"method"`
	Target      string `json:"target"`
	BodyDigest  string `json:"bodyDigest"`
	Authority   string `json:"authority"`
	ExpiresAt   int64  `json:"expiresAt"`
}

// SignedProof represents the client authentication proof extracted from HTTP or WebSocket headers.
type SignedProof struct {
	ClientID    string
	ChallengeID string
	Signature   string
}

// RequestContext describes the normalized HTTP/WS target used during signature verification.
type RequestContext struct {
	Method    string
	Authority string
	Target    string
	Bytes     []byte
}

// SignatureService issues single-use challenges and verifies ECDSA P-256 (r||s) proofs.
type SignatureService struct {
	db      *sql.DB
	clients *ClientStore
}

// NewSignatureService constructs a SignatureService.
func NewSignatureService(database *sql.DB, clients *ClientStore) *SignatureService {
	return &SignatureService{db: database, clients: clients}
}

// BodyDigest computes the lowercase hex SHA-256 digest of raw request bytes.
func BodyDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// SignaturePayload builds the Node-compatible canonical JSON array for ECDSA signing.
func SignaturePayload(ch Challenge) (string, error) {
	raw, err := marshalCompact([]string{
		"flow-batch-signature-v1",
		ch.ClientID,
		ch.ChallengeID,
		ch.Nonce,
		ch.Method,
		ch.Authority,
		ch.Target,
		ch.BodyDigest,
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ExtensionIdentity inspects request headers and Origin to resolve the caller identity.
func ExtensionIdentity(headers http.Header, host string) (string, error) {
	executorHeader := headers.Get("x-flow-executor")
	extensionHeader := headers.Get("x-flow-extension")
	origin := headers.Get("origin")

	if executorHeader != "" {
		if executorHeader != BrowserExecutorID || extensionHeader != "" || (origin != "" && origin != "http://"+host) {
			return "", Forbidden("Executor identity or Origin mismatch")
		}
		return BrowserExecutorID, nil
	}
	if !extensionIDPattern.MatchString(extensionHeader) {
		return "", BadRequest("Missing or invalid extension identity")
	}
	if origin != "" && origin != "chrome-extension://"+extensionHeader {
		return "", Forbidden("Origin mismatch")
	}
	return extensionHeader, nil
}

// CreateChallenge stores a new single-use challenge bound to client/method/authority/target/digest.
func (s *SignatureService) CreateChallenge(
	ctx context.Context,
	clientID, extensionID, method, authority, target, digest string,
	nowMs int64,
) (Challenge, error) {
	if _, err := uuid.Parse(clientID); err != nil {
		return Challenge{}, BadRequest("clientId inválido.")
	}
	if !digestPattern.MatchString(digest) {
		return Challenge{}, BadRequest("bodyDigest inválido.")
	}
	client, err := s.clients.Find(ctx, clientID)
	if err != nil {
		return Challenge{}, Unauthorized("Cliente desconhecido.")
	}
	if client.ExtensionID != extensionID || client.RevokedAt != nil {
		return Challenge{}, Forbidden("Cliente não autorizado para desafio.")
	}

	if _, err := s.db.ExecContext(ctx, `DELETE FROM challenges WHERE expires_at<=?`, nowMs); err != nil {
		return Challenge{}, err
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM challenges WHERE client_id=? AND expires_at>?`, clientID, nowMs).Scan(&count); err != nil {
		return Challenge{}, err
	}
	if count >= MaxActiveChallenges {
		return Challenge{}, TooManyRequests("Too many active challenges")
	}

	nonceBytes := make([]byte, 32)
	if _, err := rand.Read(nonceBytes); err != nil {
		return Challenge{}, err
	}
	challenge := Challenge{
		ClientID:    clientID,
		ChallengeID: uuid.NewString(),
		Nonce:       base64.RawURLEncoding.EncodeToString(nonceBytes),
		Method:      method,
		Target:      target,
		BodyDigest:  digest,
		Authority:   authority,
		ExpiresAt:   nowMs + ChallengeTTLMs,
	}
	payloadBytes, err := marshalCompact(challenge)
	if err != nil {
		return Challenge{}, err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO challenges (id, client_id, payload, expires_at) VALUES (?, ?, ?, ?)`,
		challenge.ChallengeID, clientID, string(payloadBytes), challenge.ExpiresAt,
	); err != nil {
		return Challenge{}, err
	}
	return challenge, nil
}

// VerifyProof atomically consumes the stored challenge and validates the P-256 ECDSA proof.
func (s *SignatureService) VerifyProof(
	ctx context.Context,
	proof SignedProof,
	extensionID string,
	reqCtx RequestContext,
	nowMs int64,
) (Client, error) {
	if _, err := uuid.Parse(proof.ClientID); err != nil {
		return Client{}, Unauthorized("Invalid client ID")
	}
	if _, err := uuid.Parse(proof.ChallengeID); err != nil {
		return Client{}, Unauthorized("Invalid challenge ID")
	}
	if !signaturePattern.MatchString(proof.Signature) {
		return Client{}, Unauthorized("Invalid signature format")
	}

	// Atomically delete and return challenge BEFORE cryptographic check to enforce single use.
	var payloadJSON string
	var expiresAt int64
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM challenges WHERE id=? AND client_id=? RETURNING payload, expires_at`,
		proof.ChallengeID, proof.ClientID,
	).Scan(&payloadJSON, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, Unauthorized("Challenge not found or already used")
	}
	if err != nil {
		return Client{}, err
	}
	if expiresAt <= nowMs {
		return Client{}, Unauthorized("Challenge expired")
	}

	var ch Challenge
	if err := json.Unmarshal([]byte(payloadJSON), &ch); err != nil {
		return Client{}, Unauthorized("Malformed challenge payload")
	}
	digest := BodyDigest(reqCtx.Bytes)
	if ch.ClientID != proof.ClientID ||
		ch.ChallengeID != proof.ChallengeID ||
		ch.Method != reqCtx.Method ||
		ch.Authority != reqCtx.Authority ||
		ch.Target != reqCtx.Target ||
		ch.BodyDigest != digest ||
		ch.ExpiresAt <= nowMs {
		return Client{}, Unauthorized("Challenge binding mismatch")
	}

	client, err := s.clients.Find(ctx, proof.ClientID)
	if err != nil || client.ExtensionID != extensionID || client.RevokedAt != nil {
		return Client{}, Forbidden("Client revoked or mismatched")
	}
	if err := verifyP256Signature(client.PublicKey, ch, proof.Signature); err != nil {
		return Client{}, err
	}
	return client, nil
}

// VerifyHTTP validates signature headers for an incoming HTTP request.
func (s *SignatureService) VerifyHTTP(ctx context.Context, r *http.Request, rawBody []byte, nowMs int64) (Client, error) {
	extensionID, err := ExtensionIdentity(r.Header, r.Host)
	if err != nil {
		return Client{}, err
	}
	clientID := r.Header.Get("x-flow-client")
	challengeID := r.Header.Get("x-flow-challenge")
	sig := r.Header.Get("x-flow-signature")
	if clientID == "" || challengeID == "" || sig == "" {
		return Client{}, Unauthorized("Missing proof")
	}
	target := r.URL.RequestURI()
	return s.VerifyProof(ctx, SignedProof{
		ClientID:    clientID,
		ChallengeID: challengeID,
		Signature:   sig,
	}, extensionID, RequestContext{
		Method:    r.Method,
		Authority: r.Host,
		Target:    target,
		Bytes:     rawBody,
	}, nowMs)
}

func verifyP256Signature(pk PublicKey, ch Challenge, sigBase64URL string) error {
	ecdhKey, err := pk.Validate()
	if err != nil {
		return Unauthorized("Invalid public key")
	}
	rawPub := ecdhKey.Bytes() // 65 bytes: 0x04 || X(32) || Y(32)
	pubKey := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(rawPub[1:33]),
		Y:     new(big.Int).SetBytes(rawPub[33:65]),
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(sigBase64URL)
	if err != nil || len(sigBytes) != 64 {
		return Unauthorized("Invalid signature encoding")
	}
	payload, err := SignaturePayload(ch)
	if err != nil {
		return Unauthorized("Failed to serialize signature payload")
	}
	digest := sha256.Sum256([]byte(payload))
	rInt := new(big.Int).SetBytes(sigBytes[:32])
	sInt := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(pubKey, digest[:], rInt, sInt) {
		return Unauthorized("Invalid signature")
	}
	return nil
}
