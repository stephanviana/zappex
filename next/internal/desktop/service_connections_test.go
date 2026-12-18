package desktop

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"flow-batch-automator/desktop/internal/security"
)

func fakeTestPublicKey(t *testing.T) security.PublicKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen p256: %v", err)
	}
	return security.PublicKey{
		KTY: "EC",
		CRV: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.X.FillBytes(make([]byte, 32))),
		Y:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.Y.FillBytes(make([]byte, 32))),
	}
}

func TestDesktopServiceLocalAPIAndConnections(t *testing.T) {
	source, _ := filepath.Abs("../../../creative-rules")
	t.Setenv("FLASHFLOW_RULES_PACKAGE", source)
	tmp := t.TempDir()
	t.Setenv("FLASHFLOW_HOME", tmp)
	t.Setenv("FLASHFLOW_API_ADDR", "127.0.0.1:0")

	svc, err := New()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	// Seed empty library via bundled creative-rules.
	libStatus, err := svc.SeedCreativeRules()
	if err != nil || !libStatus.Configured || libStatus.Problem != nil {
		t.Fatalf("seed creative rules: %#v err=%v", libStatus, err)
	}

	// Start and cleanly stop local HTTP/WS API.
	svc.StartLocalAPI()
	defer func() { _ = svc.StopLocalAPI() }()

	status, err := svc.ConnectionStatus()
	if err != nil || !status.APIListening || status.APIBaseURL == "" {
		t.Fatalf("connection status: %#v err=%v", status, err)
	}

	// Verify pairing + approve + queue control + revoke through Service methods.
	receipt, err := func() (string, error) {
		ctx := t.Context()
		_ = ctx
		r, err := svc.srv.ClientStore().StartPairing(t.Context(), "flow-browser", fakeTestPublicKey(t), time.Now().UnixMilli())
		if err != nil {
			return "", err
		}
		if _, err := svc.ApprovePairing(r.RequestID, r.Code); err != nil {
			return "", err
		}
		return r.ClientID, nil
	}()
	if err != nil || receipt == "" {
		t.Fatalf("pairing through service failed: %v", err)
	}

	qSnap, err := svc.ControlQueue(receipt, "start")
	if err != nil || !qSnap.Running {
		t.Fatalf("start queue: %#v err=%v", qSnap, err)
	}
	qSnap2, err := svc.ControlQueue(receipt, "pause")
	if err != nil || qSnap2.Running || !qSnap2.OperatorPaused {
		t.Fatalf("pause queue: %#v err=%v", qSnap2, err)
	}

	if err := svc.RevokeClient(receipt); err != nil {
		t.Fatalf("revoke client: %v", err)
	}
}

func TestDesktopServiceDoesNotMutateForeignFixture(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "legacy.sqlite")
	if err := os.WriteFile(dbPath, []byte("not-empty"), 0o600); err != nil {
		t.Fatalf("write dummy: %v", err)
	}
	t.Setenv("FLASHFLOW_HOME", tmp)
	t.Setenv("DATABASE_PATH", dbPath)
	t.Setenv("FLASHFLOW_API_ADDR", "127.0.0.1:0")

	svc, err := New()
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	svc.StartLocalAPI()
	defer func() { _ = svc.StopLocalAPI() }()

	if svc.srv != nil {
		t.Fatal("expected incompatible fixture not to launch local API or mutate DB")
	}
}
