package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"flow-batch-automator/desktop/internal/orders"
	"github.com/google/uuid"
)

func registerQueueAndRecoveryTools(srv *StdioServer, api *AgentClient) {
	srv.RegisterTool(ToolDef{
		Name:        "flashflow_queue_status",
		Description: "Consulta a fila, executores autorizados, estado de pausa e contagens reais de takes.",
		InputSchema: schemaObject(nil, map[string]any{"clientId": map[string]any{"type": "string"}}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				ClientID string `json:"clientId"`
			}
			_ = json.Unmarshal(args, &p)
			path := "/manage/executor"
			if p.ClientID != "" {
				path += "?clientId=" + p.ClientID
			}
			var out any
			if err := api.GetJSON(ctx, path, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_order_diagnostics",
		Description: "Consulta diagnóstico completo de takes, tentativas, checkpoints, MP4s confirmados e grupos bloqueados.",
		InputSchema: schemaObject([]string{"order"}, map[string]any{"order": schemaOrderRef()}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order json.RawMessage `json:"order"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ref, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.GetJSON(ctx, "/manage/orders/"+ref+"/diagnostics", &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_queue_control",
		Description: "Pausa ou retoma trabalhos já autorizados na fila quando solicitado no chat.",
		InputSchema: schemaObject([]string{"action", "userAuthorized"}, map[string]any{
			"action":         map[string]any{"type": "string", "enum": []string{"pause", "resume"}},
			"clientId":       map[string]any{"type": "string"},
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Action   string `json:"action"`
				ClientID string `json:"clientId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ctrlAction := "pause"
			if p.Action == "resume" {
				ctrlAction = "start"
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/executor/control", map[string]any{
				"action":   ctrlAction,
				"clientId": p.ClientID,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_cancel_order",
		Description: "Cancela um pedido ainda sem despacho.",
		InputSchema: schemaObject([]string{"order", "userAuthorized"}, map[string]any{
			"order":          schemaOrderRef(),
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order json.RawMessage `json:"order"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			id, err := resolveOrderUUID(ctx, api, p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+id+"/cancel", map[string]any{}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_clear_orders",
		Description: "Remove da lista pedidos elegíveis preservando registros e reiniciando numeração ao esvaziar.",
		InputSchema: schemaObject([]string{"orderIds", "userAuthorized"}, map[string]any{
			"orderIds":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 200},
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				OrderIDs []string `json:"orderIds"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/clear", map[string]any{"ids": p.OrderIDs}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_set_auto_retry",
		Description: "Ativa ou revoga política de até 1 repetição automática em 24h por falha anterior ao envio.",
		InputSchema: schemaObject([]string{"order", "requestId", "enabled", "userAuthorized"}, map[string]any{
			"order":          schemaOrderRef(),
			"requestId":      map[string]any{"type": "string"},
			"enabled":        map[string]any{"type": "boolean"},
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order     json.RawMessage `json:"order"`
				RequestID string          `json:"requestId"`
				Enabled   bool            `json:"enabled"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			id, err := resolveOrderUUID(ctx, api, p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+id+"/auto-retry", map[string]any{
				"requestId": p.RequestID,
				"enabled":   p.Enabled,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_close_dispatch",
		Description: "Encerra definitivamente um grupo elegível preservando resultados confirmados.",
		InputSchema: schemaObject([]string{"order", "dispatchId", "reviewHash", "preparationHash", "userAuthorized"}, map[string]any{
			"order":           schemaOrderRef(),
			"dispatchId":      map[string]any{"type": "string"},
			"reviewHash":      map[string]any{"type": "string"},
			"preparationHash": map[string]any{"type": "string"},
			"userAuthorized":  map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order           json.RawMessage `json:"order"`
				DispatchID      string          `json:"dispatchId"`
				ReviewHash      string          `json:"reviewHash"`
				PreparationHash string          `json:"preparationHash"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ref, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, fmt.Sprintf("/manage/orders/%s/dispatches/%s/close", ref, p.DispatchID), map[string]any{
				"reviewHash":      p.ReviewHash,
				"preparationHash": p.PreparationHash,
				"note":            "Grupo encerrado por solicitação no chat.",
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_wait_order",
		Description: "Consulta somente leitura; aguarda até o pedido parar, concluir ou a janela terminar.",
		InputSchema: schemaObject([]string{"order"}, map[string]any{
			"order":       schemaOrderRef(),
			"waitSeconds": map[string]any{"type": "integer", "minimum": 0, "maximum": 35, "default": 30},
		}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order       json.RawMessage `json:"order"`
				WaitSeconds *int            `json:"waitSeconds"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			key, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			waitSec := 30
			if p.WaitSeconds != nil {
				waitSec = max(0, min(35, *p.WaitSeconds))
			}
			deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
			for {
				if err := ctx.Err(); err != nil {
					return CallResult{}, err
				}
				qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				var snap orders.OrderMonitorSnapshot
				err := api.GetJSON(qCtx, "/manage/orders/"+key+"/monitor", &snap)
				cancel()
				if err != nil {
					return CallResult{}, err
				}
				remaining := time.Until(deadline)
				if snap.Status != "in_progress" || remaining <= 0 {
					return jsonResult(snap), nil
				}
				if _, uErr := uuid.Parse(snap.OrderID); uErr == nil {
					key = snap.OrderID
				}
				sleepFor := min(2*time.Second, remaining)
				timer := time.NewTimer(sleepFor)
				select {
				case <-ctx.Done():
					timer.Stop()
					return CallResult{}, ctx.Err()
				case <-timer.C:
				}
			}
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_replace_order_image_model",
		Description: "Substitui o modelo de imagem de um pedido despachado intacto e com fila pausada.",
		InputSchema: schemaObject([]string{"number", "requestId", "preparationHash", "imageModel", "userAuthorized"}, map[string]any{
			"number":          map[string]any{"type": "integer", "minimum": 1},
			"requestId":       map[string]any{"type": "string"},
			"preparationHash": map[string]any{"type": "string", "pattern": "^[a-f0-9]{64}$"},
			"imageModel":      map[string]any{"type": "string"},
			"userAuthorized":  map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number          int    `json:"number"`
				RequestID       string `json:"requestId"`
				PreparationHash string `json:"preparationHash"`
				ImageModel      string `json:"imageModel"`
				UserAuthorized  bool   `json:"userAuthorized"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			var info struct {
				Order orders.Summary `json:"order"`
			}
			if err := api.GetJSON(ctx, fmt.Sprintf("/manage/orders/%d", p.Number), &info); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+info.Order.ID+"/image-model-replacements", map[string]any{
				"requestId":       p.RequestID,
				"preparationHash": p.PreparationHash,
				"imageModel":      p.ImageModel,
				"userAuthorized":  p.UserAuthorized,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})
}

func resolveOrderUUID(ctx context.Context, api *AgentClient, raw json.RawMessage) (string, error) {
	ref, err := parseOrderRef(raw)
	if err != nil {
		return "", err
	}
	if _, uErr := uuid.Parse(ref); uErr == nil {
		return ref, nil
	}
	var info struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
	}
	if err := api.GetJSON(ctx, "/manage/orders/"+ref, &info); err != nil {
		return "", err
	}
	return info.Order.ID, nil
}
