package flowexec

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"

	"flow-batch-automator/desktop/internal/security"
)

type storedIdentity struct {
	Version    int                `json:"version"`
	PublicKey  security.PublicKey `json:"publicKey"`
	PrivateKey string             `json:"privateKey"`
}

// ExecutorIdentity holds the local persistent ECDSA P-256 identity used for executor auth.
type ExecutorIdentity struct {
	PublicKey  security.PublicKey
	privateKey *ecdsa.PrivateKey
}

// LoadOrCreateIdentity reads <home>/executor-identity.json or atomically creates a new P-256 keypair.
func LoadOrCreateIdentity(home string) (*ExecutorIdentity, error) {
	path := filepath.Join(home, "executor-identity.json")
	if id, err := readIdentityFile(path); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, NewExecutionError("executor_identity_invalid", "A identidade local é inválida ou não pode ser lida. Nenhuma identidade será substituída automaticamente.", true, false)
	}

	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	pub := security.PublicKey{
		KTY: "EC",
		CRV: "P-256",
		X:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.X.FillBytes(make([]byte, 32))),
		Y:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.Y.FillBytes(make([]byte, 32))),
	}
	raw, err := json.MarshalIndent(storedIdentity{
		Version:    1,
		PublicKey:  pub,
		PrivateKey: base64.StdEncoding.EncodeToString(der),
	}, "", "  ")
	if err != nil {
		return nil, err
	}

	tmp, err := os.CreateTemp(home, ".identity-*.tmp")
	if err != nil {
		return nil, err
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
		return nil, err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Link(tmpName, path); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	_ = os.Remove(tmpName)
	cleanup = false
	return readIdentityFile(path)
}

// SignIEEEP1363 signs payload with ECDSA SHA-256 returning 64-byte (r||s) base64url without padding.
func (id *ExecutorIdentity) SignIEEEP1363(payload string) (string, error) {
	digest := sha256.Sum256([]byte(payload))
	r, s, err := ecdsa.Sign(rand.Reader, id.privateKey, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return base64.RawURLEncoding.EncodeToString(sig), nil
}

func readIdentityFile(path string) (*ExecutorIdentity, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var st storedIdentity
	if err := json.Unmarshal(raw, &st); err != nil || st.Version != 1 {
		return nil, fmt.Errorf("invalid identity format")
	}
	if _, err := st.PublicKey.Validate(); err != nil {
		return nil, err
	}
	der, err := base64.StdEncoding.DecodeString(st.PrivateKey)
	if err != nil {
		return nil, err
	}
	parsedKey, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, err
	}
	priv, ok := parsedKey.(*ecdsa.PrivateKey)
	if !ok || priv.Curve != elliptic.P256() {
		return nil, fmt.Errorf("unexpected private key type")
	}
	ecdhKey, _ := st.PublicKey.Validate()
	rawPub := ecdhKey.Bytes()
	pub := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(rawPub[1:33]),
		Y:     new(big.Int).SetBytes(rawPub[33:65]),
	}
	probe := sha256.Sum256([]byte("flow-browser-key-integrity"))
	r, s, err := ecdsa.Sign(rand.Reader, priv, probe[:])
	if err != nil || !ecdsa.Verify(pub, probe[:], r, s) {
		return nil, fmt.Errorf("keypair verification failed")
	}
	return &ExecutorIdentity{
		PublicKey:  st.PublicKey,
		privateKey: priv,
	}, nil
}
