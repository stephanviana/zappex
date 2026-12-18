package flowexec

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/queue"
	"flow-batch-automator/desktop/internal/security"
	"github.com/coder/websocket"
)

type Worker struct {
	cfg     browser.Config
	api     *ExecutorAPI
	conn    *websocket.Conn
	cancel  context.CancelFunc
	done    chan struct{}
	writeMu sync.Mutex
	mu      sync.Mutex
	status  WorkerStatus
}

func StartWorker(ctx context.Context, cfg browser.Config, api *ExecutorAPI, release func()) (*Worker, error) {
	id, err := api.ClientID()
	if err != nil {
		return nil, err
	}
	challenge, signature, err := api.IssueProof(ctx, "GET", "/ws", nil)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.Dial(ctx, strings.Replace(api.BaseURL(), "http:", "ws:", 1)+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {api.BaseURL()}, "X-Flow-Executor": {security.BrowserExecutorID}}})
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(4 * 1024 * 1024)
	runCtx, cancel := context.WithCancel(context.Background())
	w := &Worker{cfg: cfg, api: api, conn: conn, cancel: cancel, done: make(chan struct{}), status: WorkerStatus{ClientID: id}}
	err = w.send(ctx, map[string]any{"type": "authenticate", "clientId": id, "challengeId": challenge.ChallengeID, "signature": signature, "protocolVersion": security.BrowserProtocolVersion})
	if err == nil {
		err = w.authenticate(ctx)
	}
	if err != nil {
		cancel()
		conn.CloseNow()
		return nil, err
	}
	w.status.Running = true
	go w.run(runCtx, release)
	return w, nil
}

func (w *Worker) authenticate(ctx context.Context) error {
	bounded, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	_, raw, err := w.conn.Read(bounded)
	if err != nil {
		return err
	}
	var ack struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &ack) != nil || ack.Type != "authenticated" {
		return errors.New("Conexão do executor não confirmada.")
	}
	return nil
}

func (w *Worker) Status() WorkerStatus { w.mu.Lock(); defer w.mu.Unlock(); return w.status }
func (w *Worker) Stop()                { w.cancel(); w.conn.CloseNow(); <-w.done }
func (w *Worker) send(ctx context.Context, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	bounded, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return w.conn.Write(bounded, websocket.MessageText, raw)
}

func (w *Worker) run(ctx context.Context, release func()) {
	defer close(w.done)
	defer release()
	defer w.conn.CloseNow()
	defer w.cancel()
	commands := make(chan queue.FlowExecuteMessage, 1)
	var jobs sync.WaitGroup
	jobs.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case command := <-commands:
				ExecuteTake(ctx, w.cfg, command, func(event any) error { return w.send(ctx, event) })
			}
		}
	})
	jobs.Go(func() {
		for ctx.Err() == nil {
			if err := w.processDispatch(ctx); err != nil {
				w.fail("O despacho exige revisão. Confira o diagnóstico do pedido.")
				return
			}
			if err := delayContext(ctx, 2*time.Second); err != nil {
				return
			}
		}
	})
	err := w.readCommands(ctx, commands)
	interrupted := err != nil && ctx.Err() == nil
	w.cancel()
	w.conn.CloseNow()
	jobs.Wait()
	w.mu.Lock()
	w.status.Running = false
	if interrupted && w.status.Error == "" {
		w.status.Error = "Conexão interrompida. Nenhuma tentativa foi reenviada."
	}
	w.mu.Unlock()
}

func (w *Worker) fail(message string) {
	w.mu.Lock()
	w.status.Error = message
	w.mu.Unlock()
	w.cancel()
	w.conn.CloseNow()
}
func (w *Worker) readCommands(ctx context.Context, commands chan<- queue.FlowExecuteMessage) error {
	for {
		_, raw, err := w.conn.Read(ctx)
		if err != nil {
			return err
		}
		var header struct {
			Type string `json:"type"`
		}
		if err = json.Unmarshal(raw, &header); err != nil {
			return err
		}
		switch header.Type {
		case "revoked":
			return errors.New("executor revogado")
		case "flow-execute":
			var command queue.FlowExecuteMessage
			if err = json.Unmarshal(raw, &command); err != nil {
				return err
			}
			select {
			case commands <- command:
			case <-ctx.Done():
				return ctx.Err()
			}
		case "pong":
		default:
			return errors.New("mensagem desconhecida do orquestrador")
		}
	}
}
