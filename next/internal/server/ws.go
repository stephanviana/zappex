package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

const wsAuthTimeout = 7 * time.Second

type activeConn struct {
	connectionID    string
	clientID        string
	protocolVersion int
	conn            *websocket.Conn
	writeMu         sync.Mutex
}

// Hub tracks authenticated executor WebSocket connections and delivers flow-execute frames.
type Hub struct {
	srv *Server

	mu    sync.RWMutex
	conns map[string]*activeConn // keyed by clientID
}

// NewHub creates a WebSocket connection hub linked to srv.
func NewHub(srv *Server) *Hub {
	return &Hub{
		srv:   srv,
		conns: make(map[string]*activeConn),
	}
}

// IsConnected implements queue.Transport by reporting active client connection IDs.
func (h *Hub) IsConnected(clientID string) (string, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.conns[clientID]
	if !ok {
		return "", false
	}
	return c.connectionID, true
}

// IsClientConnected reports whether clientID currently holds an authenticated WebSocket.
func (h *Hub) IsClientConnected(clientID string) bool {
	_, ok := h.IsConnected(clientID)
	return ok
}

// SendExecute implements queue.Transport by writing a FlowExecuteMessage over WebSocket.
func (h *Hub) SendExecute(clientID, connectionID string, msg queue.FlowExecuteMessage) error {
	h.mu.RLock()
	c, ok := h.conns[clientID]
	h.mu.RUnlock()
	if !ok || c.connectionID != connectionID {
		return errors.New("executor desconectado")
	}
	payload, err := batches.MarshalCompact(msg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.conn.Write(ctx, websocket.MessageText, payload)
}

// RevokeClient sends a revocation notice and closes any active socket for clientID.
func (h *Hub) RevokeClient(clientID string) {
	h.mu.Lock()
	c, ok := h.conns[clientID]
	if ok {
		delete(h.conns, clientID)
	}
	h.mu.Unlock()
	if !ok {
		return
	}
	payload, _ := batches.MarshalCompact(map[string]string{"type": "revoked"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.writeMu.Lock()
	_ = c.conn.Write(ctx, websocket.MessageText, payload)
	c.writeMu.Unlock()
	_ = c.conn.Close(websocket.StatusNormalClosure, "Client revoked")
}

// CloseAll terminates every active executor socket cleanly during server shutdown.
func (h *Hub) CloseAll() {
	h.mu.Lock()
	all := make([]*activeConn, 0, len(h.conns))
	for id, c := range h.conns {
		all = append(all, c)
		delete(h.conns, id)
	}
	h.mu.Unlock()
	for _, c := range all {
		_ = c.conn.Close(websocket.StatusGoingAway, "Server stopping")
	}
}

func (h *Hub) handleWS(w http.ResponseWriter, r *http.Request) {
	extID, err := security.ExtensionIdentity(r.Header, r.Host)
	if err != nil {
		writeError(w, err)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Origin/ExtensionIdentity already validated above & below.
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(256 * 1024)

	authCtx, cancelAuth := context.WithTimeout(r.Context(), wsAuthTimeout)
	_, rawAuth, err := conn.Read(authCtx)
	cancelAuth()
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "Auth timeout")
		return
	}

	var authFrame struct {
		Type            string `json:"type"`
		ClientID        string `json:"clientId"`
		ChallengeID     string `json:"challengeId"`
		Signature       string `json:"signature"`
		ProtocolVersion int    `json:"protocolVersion"`
	}
	if err := json.Unmarshal(rawAuth, &authFrame); err != nil || authFrame.Type != "authenticate" {
		_ = conn.Close(websocket.StatusPolicyViolation, "Invalid auth frame")
		return
	}
	if authFrame.ProtocolVersion != 9 && authFrame.ProtocolVersion != security.BrowserProtocolVersion {
		_ = conn.Close(websocket.StatusPolicyViolation, "Unsupported protocol version")
		return
	}

	nowMs := time.Now().UnixMilli()
	client, err := h.srv.sigs.VerifyProof(r.Context(), security.SignedProof{
		ClientID:    authFrame.ClientID,
		ChallengeID: authFrame.ChallengeID,
		Signature:   authFrame.Signature,
	}, extID, security.RequestContext{
		Method:    http.MethodGet,
		Authority: r.Host,
		Target:    "/ws",
		Bytes:     nil,
	}, nowMs)
	if err != nil || client.AuthorizedAt == nil || client.RevokedAt != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "Authentication denied")
		return
	}

	connectionID := uuid.NewString()
	ac := &activeConn{
		connectionID:    connectionID,
		clientID:        client.ID,
		protocolVersion: authFrame.ProtocolVersion,
		conn:            conn,
	}

	h.mu.Lock()
	previous := h.conns[client.ID]
	h.conns[client.ID] = ac
	h.mu.Unlock()
	if previous != nil {
		_ = previous.conn.Close(websocket.StatusNormalClosure, "Superseded")
	}

	ack, _ := batches.MarshalCompact(map[string]any{
		"type":            "authenticated",
		"connectionId":    connectionID,
		"protocolVersion": authFrame.ProtocolVersion,
	})
	ac.writeMu.Lock()
	writeErr := conn.Write(r.Context(), websocket.MessageText, ack)
	ac.writeMu.Unlock()
	if writeErr != nil {
		h.disconnect(ac)
		return
	}

	h.srv.engine.Wake()
	h.readLoop(r.Context(), ac)
	h.disconnect(ac)
}

func (h *Hub) readLoop(ctx context.Context, ac *activeConn) {
	for {
		_, raw, err := ac.conn.Read(ctx)
		if err != nil {
			return
		}
		var header struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &header); err != nil {
			_ = ac.conn.Close(4001, "Invalid message")
			return
		}

		nowMs := time.Now().UnixMilli()
		switch header.Type {
		case "ping":
			pong, _ := batches.MarshalCompact(map[string]string{"type": "pong"})
			ac.writeMu.Lock()
			_ = ac.conn.Write(ctx, websocket.MessageText, pong)
			ac.writeMu.Unlock()
		case "queue-checkpoint":
			var cp queue.QueueCheckpointMessage
			if err := json.Unmarshal(raw, &cp); err != nil {
				_ = ac.conn.Close(4001, "Invalid checkpoint")
				return
			}
			if err := h.srv.mutations.RecordCheckpoint(ctx, ac.clientID, ac.connectionID, cp, nowMs); err != nil {
				_ = ac.conn.Close(4001, "Invalid checkpoint")
				return
			}
		case "queue-progress":
			var prog queue.QueueProgressMessage
			if err := json.Unmarshal(raw, &prog); err != nil {
				_ = ac.conn.Close(4001, "Invalid progress")
				return
			}
			if err := h.srv.mutations.ApplyProgress(ctx, ac.clientID, ac.connectionID, prog, nowMs); err != nil {
				_ = ac.conn.Close(4001, "Invalid progress")
				return
			}
			if prog.State == "completed" || prog.State == "failed" || prog.State == "uncertain" {
				h.srv.engine.Wake()
			}
		case "simulation-progress":
			var sim struct {
				SimulationID string `json:"simulationId"`
				State        string `json:"state"`
				Reason       string `json:"reason"`
			}
			if err := json.Unmarshal(raw, &sim); err == nil && sim.SimulationID != "" {
				_ = h.srv.sims.Transition(ctx, sim.SimulationID, sim.State, sim.Reason, nowMs)
			}
		default:
			_ = ac.conn.Close(4001, "Unsupported message type")
			return
		}
	}
}

func (h *Hub) disconnect(ac *activeConn) {
	h.mu.Lock()
	if cur, ok := h.conns[ac.clientID]; ok && cur.connectionID == ac.connectionID {
		delete(h.conns, ac.clientID)
	}
	h.mu.Unlock()
	_ = ac.conn.Close(websocket.StatusNormalClosure, "Closed")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	nowMs := time.Now().UnixMilli()
	_ = h.srv.sims.InterruptConnection(ctx, ac.connectionID, nowMs)
	_ = h.srv.engine.OnDisconnect(ctx, ac.connectionID, nowMs)
}
