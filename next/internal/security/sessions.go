package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// SessionDuration matches the 30-minute management cookie lifetime.
	SessionDuration = 30 * time.Minute
	maxSessions     = 128
	cookieName      = "flow_session"
)

type sessionEntry struct {
	authority string
	expiresAt time.Time
}

// LocalSessions issues and verifies HttpOnly SameSite=Strict management cookies.
type LocalSessions struct {
	mu       sync.Mutex
	sessions map[string]sessionEntry
}

// NewLocalSessions constructs an in-memory local management session store.
func NewLocalSessions() *LocalSessions {
	return &LocalSessions{sessions: make(map[string]sessionEntry)}
}

// Open allocates a fresh session token and writes its Set-Cookie header on /manage.
func (s *LocalSessions) Open(w http.ResponseWriter, r *http.Request, now time.Time) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := tokenDigest(token)

	s.mu.Lock()
	s.pruneLocked(now)
	if len(s.sessions) >= maxSessions {
		for k := range s.sessions {
			delete(s.sessions, k)
			if len(s.sessions) < maxSessions {
				break
			}
		}
	}
	s.sessions[digest] = sessionEntry{
		authority: r.Host,
		expiresAt: now.Add(SessionDuration),
	}
	s.mu.Unlock()

	w.Header().Add("Set-Cookie", fmt.Sprintf(
		"%s=%s; Path=/manage; HttpOnly; SameSite=Strict; Max-Age=%d",
		cookieName, token, int(SessionDuration.Seconds()),
	))
	return nil
}

// Renew refreshes an active management cookie or creates a new one after validating headers.
func (s *LocalSessions) Renew(w http.ResponseWriter, r *http.Request, now time.Time) error {
	if err := validateManagementHeaders(r); err != nil {
		return err
	}
	token := readSessionCookie(r)
	if token != "" {
		digest := tokenDigest(token)
		s.mu.Lock()
		entry, ok := s.sessions[digest]
		if ok && entry.expiresAt.After(now) && entry.authority == r.Host {
			entry.expiresAt = now.Add(SessionDuration)
			s.sessions[digest] = entry
			s.mu.Unlock()
			w.Header().Add("Set-Cookie", fmt.Sprintf(
				"%s=%s; Path=/manage; HttpOnly; SameSite=Strict; Max-Age=%d",
				cookieName, token, int(SessionDuration.Seconds()),
			))
			return nil
		}
		s.mu.Unlock()
	}
	return s.Open(w, r, now)
}

// Require enforces headers, same-origin checks, and a valid unexpired management session cookie.
func (s *LocalSessions) Require(r *http.Request, now time.Time) error {
	if err := validateManagementHeaders(r); err != nil {
		return err
	}
	token := readSessionCookie(r)
	if token == "" {
		return SessionRequired("Sessão de gestão expirada ou ausente.")
	}
	digest := tokenDigest(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	entry, ok := s.sessions[digest]
	if !ok || !entry.expiresAt.After(now) || entry.authority != r.Host {
		return SessionRequired("Sessão de gestão expirada ou inválida.")
	}
	return nil
}

func (s *LocalSessions) pruneLocked(now time.Time) {
	for k, v := range s.sessions {
		if !v.expiresAt.After(now) {
			delete(s.sessions, k)
		}
	}
}

func validateManagementHeaders(r *http.Request) error {
	if r.Header.Get("x-flow-management") != "1" {
		return Forbidden("Management header required")
	}
	origin := r.Header.Get("origin")
	expected := "http://" + r.Host
	if origin != "" && origin != expected {
		return Forbidden("Management origin mismatch")
	}
	if r.Method != http.MethodGet && origin != expected {
		return Forbidden("Management origin required")
	}
	if r.Header.Get("sec-fetch-site") == "cross-site" {
		return Forbidden("Cross-site management denied")
	}
	return nil
}

func readSessionCookie(r *http.Request) string {
	rawCookie := r.Header.Get("cookie")
	if rawCookie == "" {
		return ""
	}
	for _, part := range strings.Split(rawCookie, ";") {
		trimmed := strings.TrimSpace(part)
		if strings.HasPrefix(trimmed, cookieName+"=") {
			return strings.TrimPrefix(trimmed, cookieName+"=")
		}
	}
	return ""
}

func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
