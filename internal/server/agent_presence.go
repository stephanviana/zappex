package server

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"flashflow/internal/security"
	"github.com/google/uuid"
)

type MCPAgent struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version,omitempty"`
	LastSeen int64  `json:"lastSeen"`
}
type agentEntry struct {
	MCPAgent
	owner [32]byte
}
type agentPresence struct {
	mu      sync.Mutex
	entries map[string]agentEntry
}

func (p *agentPresence) prune(now int64) {
	for id, v := range p.entries {
		if now-v.LastSeen > 60000 {
			delete(p.entries, id)
		}
	}
}
func (s *Server) MCPAgents() []MCPAgent {
	p := &s.agents
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune(time.Now().UnixMilli())
	out := []MCPAgent{}
	for _, v := range p.entries {
		out = append(out, v.MCPAgent)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Server) handleAgentPresence(w http.ResponseWriter, r *http.Request) {
	raw, err := readLimitedBody(w, r, 4096)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		MCPAgent
		Closed bool `json:"closed"`
	}
	if json.Unmarshal(raw, &body) != nil || uuid.Validate(body.ID) != nil || len(body.Name) > 120 || len(body.Version) > 80 {
		writeError(w, security.BadRequest("Identificação MCP inválida."))
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		body.Name = "Cliente MCP"
	}
	cookie, err := r.Cookie("flow_session")
	if err != nil {
		writeError(w, security.Forbidden("Sessão MCP ausente."))
		return
	}
	owner := sha256.Sum256([]byte(cookie.Value))
	p := &s.agents
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prune(time.Now().UnixMilli())
	if prev, exists := p.entries[body.ID]; exists && prev.owner != owner {
		writeError(w, security.Forbidden("Conexão pertence a outra sessão."))
		return
	}
	if body.Closed {
		delete(p.entries, body.ID)
	} else {
		if p.entries == nil {
			p.entries = map[string]agentEntry{}
		}
		if _, exists := p.entries[body.ID]; !exists && len(p.entries) >= 128 {
			writeError(w, security.Conflict("Limite de conexões MCP atingido."))
			return
		}
		body.LastSeen = time.Now().UnixMilli()
		p.entries[body.ID] = agentEntry{body.MCPAgent, owner}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
