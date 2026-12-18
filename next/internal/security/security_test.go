package security

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/db"
)

func testP256KeyPair(t *testing.T) (*ecdsa.PrivateKey, PublicKey) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-256 key: %v", err)
	}
	xb := priv.PublicKey.X.FillBytes(make([]byte, 32))
	yb := priv.PublicKey.Y.FillBytes(make([]byte, 32))
	return priv, PublicKey{
		KTY: "EC",
		CRV: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(xb),
		Y:   base64.RawURLEncoding.EncodeToString(yb),
	}
}

func signChallengeP1363(t *testing.T, priv *ecdsa.PrivateKey, ch Challenge) string {
	t.Helper()
	payload, err := SignaturePayload(ch)
	if err != nil {
		t.Fatalf("signature payload: %v", err)
	}
	digest := sha256.Sum256([]byte(payload))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatalf("ecdsa sign: %v", err)
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	return base64.RawURLEncoding.EncodeToString(raw)
}

func TestPairingSignaturesAndSessions(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "security.sqlite")
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	clients := NewClientStore(database)
	sigs := NewSignatureService(database, clients)
	now := int64(1_700_000_000_000)

	priv, pub := testP256KeyPair(t)

	// Start pairing for flow-browser native executor.
	receipt, err := clients.StartPairing(ctx, BrowserExecutorID, pub, now)
	if err != nil {
		t.Fatalf("start pairing: %v", err)
	}
	if len(receipt.Code) != 6 {
		t.Fatalf("expected 6-digit pairing code, got %q", receipt.Code)
	}

	// Wrong code fails, correct code approves.
	if _, err := clients.ApprovePairing(ctx, receipt.RequestID, "000000", now+1000); err == nil && receipt.Code != "000000" {
		t.Fatal("expected wrong pairing code to fail")
	}
	approved, err := clients.ApprovePairing(ctx, receipt.RequestID, receipt.Code, now+1000)
	if err != nil {
		t.Fatalf("approve pairing: %v", err)
	}
	if approved.AuthorizedAt == nil {
		t.Fatal("expected authorizedAt timestamp")
	}

	// Authorized check passes, extension mismatch rejected.
	if _, err := clients.Authorized(ctx, approved.ID, BrowserExecutorID); err != nil {
		t.Fatalf("authorized check: %v", err)
	}
	if _, err := clients.Authorized(ctx, approved.ID, strings.Repeat("a", 32)); err == nil {
		t.Fatal("expected extension mismatch rejection")
	}

	// Sign an HTTP POST request and verify IEEE P1363 signature + single-use challenge consumption.
	body := []byte(`{"running":true}`)
	challenge, err := sigs.CreateChallenge(ctx, approved.ID, BrowserExecutorID, "POST", "127.0.0.1:4319", "/api/queue/heartbeat", BodyDigest(body), now+2000)
	if err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	sig := signChallengeP1363(t, priv, challenge)

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4319/api/queue/heartbeat", strings.NewReader(string(body)))
	req.Host = "127.0.0.1:4319"
	req.Header.Set("x-flow-executor", BrowserExecutorID)
	req.Header.Set("origin", "http://127.0.0.1:4319")
	req.Header.Set("x-flow-client", approved.ID)
	req.Header.Set("x-flow-challenge", challenge.ChallengeID)
	req.Header.Set("x-flow-signature", sig)

	verified, err := sigs.VerifyHTTP(ctx, req, body, now+3000)
	if err != nil {
		t.Fatalf("verify http: %v", err)
	}
	if verified.ID != approved.ID {
		t.Fatalf("verified client mismatch: %s vs %s", verified.ID, approved.ID)
	}

	// Replay with same challenge fails atomically.
	if _, err := sigs.VerifyHTTP(ctx, req, body, now+3500); err == nil {
		t.Fatal("expected challenge replay to be rejected")
	}

	// Revoke client blocks further challenges & authorization.
	if err := clients.RevokeClient(ctx, approved.ID, now+4000); err != nil {
		t.Fatalf("revoke client: %v", err)
	}
	if _, err := clients.Authorized(ctx, approved.ID, BrowserExecutorID); err == nil {
		t.Fatal("expected revoked client to fail Authorized")
	}
}

func TestLocalSessionsAndSimulations(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "sessions.sqlite")
	database, err := db.OpenReadWrite(ctx, dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer database.Close()

	sessions := NewLocalSessions()
	baseNow := time.Unix(1_700_000_000, 0)

	openReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4319/orders", nil)
	openReq.Host = "127.0.0.1:4319"
	rec := httptest.NewRecorder()
	if err := sessions.Open(rec, openReq, baseNow); err != nil {
		t.Fatalf("open session: %v", err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "flow_session" {
		t.Fatalf("unexpected session cookies: %#v", cookies)
	}

	// Valid management request succeeds.
	mgmtReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4319/manage/orders", strings.NewReader("{}"))
	mgmtReq.Host = "127.0.0.1:4319"
	mgmtReq.Header.Set("origin", "http://127.0.0.1:4319")
	mgmtReq.Header.Set("x-flow-management", "1")
	mgmtReq.AddCookie(cookies[0])
	if err := sessions.Require(mgmtReq, baseNow.Add(time.Minute)); err != nil {
		t.Fatalf("require session: %v", err)
	}

	// Missing X-Flow-Management fails with 403; expired cookie returns MANAGEMENT_SESSION_REQUIRED.
	badHeaderReq := mgmtReq.Clone(ctx)
	badHeaderReq.Header.Del("x-flow-management")
	if err := sessions.Require(badHeaderReq, baseNow.Add(time.Minute)); err == nil {
		t.Fatal("expected missing x-flow-management error")
	}
	expiredErr := sessions.Require(mgmtReq, baseNow.Add(SessionDuration+time.Second))
	if coded, ok := AsCodedError(expiredErr); !ok || coded.Code != CodeManagementSessionRequired {
		t.Fatalf("expected MANAGEMENT_SESSION_REQUIRED, got %v", expiredErr)
	}

	// Simulations lifecycle.
	clients := NewClientStore(database)
	_, pub := testP256KeyPair(t)
	r, _ := clients.StartPairing(ctx, strings.Repeat("a", 32), pub, 1000)
	c, _ := clients.ApprovePairing(ctx, r.RequestID, r.Code, 1100)
	sims := NewSimulationStore(database)
	sim, created, err := sims.Create(ctx, c.ID, "conn-1", "req-1", 500, 1200)
	if err != nil || !created {
		t.Fatalf("create simulation: %v created=%v", err, created)
	}
	if err := sims.InterruptConnection(ctx, "conn-1", 1500); err != nil {
		t.Fatalf("interrupt connection: %v", err)
	}
	list, err := sims.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != sim.ID || list[0].State != "interrupted" {
		t.Fatalf("unexpected simulation list: %#v err=%v", list, err)
	}
}
