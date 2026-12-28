package mcp

import (
	"context"
	"encoding/json"
	"errors"
)

func registerTakeAndRevisionTools(srv *StdioServer, api *AgentClient) {
	srv.RegisterTool(ToolDef{
		Name:        "flashflow_review_take",
		Description: "Consulta um take com falha ou concluído, a imagem registrada, textos, tentativas e instruções capturadas.",
		InputSchema: schemaObject([]string{"taskId"}, map[string]any{"taskId": map[string]any{"type": "string"}}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				TaskID string `json:"taskId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.GetJSON(ctx, "/manage/takes/"+p.TaskID+"/review", &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_prepare_take_revision",
		Description: "Prepara revisão de copy/prompt preservando a imagem confirmada e opcionalmente enfileira (execute=true, userAuthorized=true).",
		InputSchema: schemaObject([]string{"taskId", "requestId", "expectedRevision", "content"}, map[string]any{
			"taskId":           map[string]any{"type": "string"},
			"requestId":        map[string]any{"type": "string"},
			"expectedRevision": map[string]any{"type": "integer", "minimum": 0},
			"content": schemaObject([]string{"copy", "videoPrompt", "reason"}, map[string]any{
				"copy": map[string]any{"type": "string", "description": "Fala exata. Use string vazia para uma cena sem fala."}, "videoPrompt": map[string]any{"type": "string"}, "reason": map[string]any{"type": "string"},
			}),
			"execute":        map[string]any{"type": "boolean"},
			"userAuthorized": map[string]any{"type": "boolean"},
			"startQueue":     map[string]any{"type": "boolean"},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				TaskID           string         `json:"taskId"`
				RequestID        string         `json:"requestId"`
				ExpectedRevision int            `json:"expectedRevision"`
				Content          map[string]any `json:"content"`
				Execute          bool           `json:"execute"`
				UserAuthorized   bool           `json:"userAuthorized"`
				StartQueue       *bool          `json:"startQueue"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			if p.Execute && !p.UserAuthorized {
				return CallResult{}, errors.New("A execução exige pedido de revisão e geração no chat (userAuthorized=true).")
			}
			startQ := true
			if p.StartQueue != nil {
				startQ = *p.StartQueue
			}
			body := map[string]any{
				"requestId":        p.RequestID,
				"expectedRevision": p.ExpectedRevision,
				"content":          p.Content,
			}
			if p.Execute {
				body["execution"] = map[string]any{"userAuthorized": true, "startQueue": startQ}
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/takes/"+p.TaskID+"/revisions", body, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_approve_take_revision",
		Description: "Enfileira uma versão revisada preparada anteriormente sem nova imagem.",
		InputSchema: schemaObject([]string{"taskId", "revisionId", "userAuthorized"}, map[string]any{
			"taskId":         map[string]any{"type": "string"},
			"revisionId":     map[string]any{"type": "string"},
			"requestId":      map[string]any{"type": "string"},
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
			"startQueue":     map[string]any{"type": "boolean"},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				TaskID         string `json:"taskId"`
				RevisionID     string `json:"revisionId"`
				RequestID      string `json:"requestId"`
				UserAuthorized bool   `json:"userAuthorized"`
				StartQueue     bool   `json:"startQueue"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			if p.RequestID == "" {
				p.RequestID = p.RevisionID
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/takes/"+p.TaskID+"/revisions/approve", map[string]any{
				"revisionId":     p.RevisionID,
				"requestId":      p.RequestID,
				"userAuthorized": p.UserAuthorized,
				"startQueue":     p.StartQueue,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_authorize_download_recovery",
		Description: "Autoriza recuperar apenas o download de um vídeo já enviado pelo navegador em take incerto.",
		InputSchema: schemaObject([]string{"taskId", "requestId", "expectedRevision", "userAuthorized"}, map[string]any{
			"taskId":           map[string]any{"type": "string"},
			"requestId":        map[string]any{"type": "string"},
			"expectedRevision": map[string]any{"type": "integer", "minimum": 0},
			"userAuthorized":   map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				TaskID           string `json:"taskId"`
				RequestID        string `json:"requestId"`
				ExpectedRevision int    `json:"expectedRevision"`
				UserAuthorized   bool   `json:"userAuthorized"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/takes/"+p.TaskID+"/download-recovery", map[string]any{
				"requestId":        p.RequestID,
				"expectedRevision": p.ExpectedRevision,
				"userAuthorized":   p.UserAuthorized,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_download_recovery_status",
		Description: "Consulta a recuperação de download sem iniciar ou repetir gerações.",
		InputSchema: schemaObject([]string{"recoveryId"}, map[string]any{"recoveryId": map[string]any{"type": "string"}}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				RecoveryID string `json:"recoveryId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.GetJSON(ctx, "/manage/download-recoveries/"+p.RecoveryID, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_cancel_take",
		Description: "Cancela um take pendente ('queued') preservando o histórico.",
		InputSchema: schemaObject([]string{"order", "taskId", "expectedRevision", "userAuthorized"}, map[string]any{
			"order":            schemaOrderRef(),
			"taskId":           map[string]any{"type": "string"},
			"expectedRevision": map[string]any{"type": "integer", "minimum": 0},
			"userAuthorized":   map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order            json.RawMessage `json:"order"`
				TaskID           string          `json:"taskId"`
				ExpectedRevision int             `json:"expectedRevision"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ref, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+ref+"/diagnostics/cancel", map[string]any{
				"taskId":           p.TaskID,
				"expectedRevision": p.ExpectedRevision,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_resolve_take",
		Description: "Registra a decisão autorizada sobre um take incerto, sem retomar a fila. Confira task.review e prefira recuperar o download se canRecover. Use failed para encerrar e not_submitted apenas após confirmar ausência de envio.",
		InputSchema: schemaObject([]string{"order", "taskId", "expectedRevision", "outcome", "userAuthorized"}, map[string]any{
			"order":            schemaOrderRef(),
			"taskId":           map[string]any{"type": "string"},
			"expectedRevision": map[string]any{"type": "integer", "minimum": 0},
			"outcome":          map[string]any{"type": "string", "enum": []string{"failed", "not_submitted"}},
			"note":             map[string]any{"type": "string"},
			"userAuthorized":   map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order            json.RawMessage `json:"order"`
				TaskID           string          `json:"taskId"`
				ExpectedRevision int             `json:"expectedRevision"`
				Outcome          string          `json:"outcome"`
				Note             string          `json:"note"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ref, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			note := p.Note
			if note == "" {
				note = "Falha revisada por solicitação no chat."
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+ref+"/diagnostics/resolve", map[string]any{
				"taskId":           p.TaskID,
				"expectedRevision": p.ExpectedRevision,
				"outcome":          p.Outcome,
				"note":             note,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_retry_take",
		Description: "Enfileira uma nova tentativa de take com falha confirmada respeitando imagem já existente e zero fallback.",
		InputSchema: schemaObject([]string{"order", "taskId", "expectedRevision", "requestId", "confirmedFailure", "imageGenerations", "userAuthorized"}, map[string]any{
			"order":            schemaOrderRef(),
			"taskId":           map[string]any{"type": "string"},
			"expectedRevision": map[string]any{"type": "integer", "minimum": 0},
			"requestId":        map[string]any{"type": "string"},
			"confirmedFailure": map[string]any{"type": "boolean", "const": true},
			"imageGenerations": map[string]any{"type": "integer", "enum": []int{0, 1}},
			"startQueue":       map[string]any{"type": "boolean"},
			"userAuthorized":   map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Order            json.RawMessage `json:"order"`
				TaskID           string          `json:"taskId"`
				ExpectedRevision int             `json:"expectedRevision"`
				RequestID        string          `json:"requestId"`
				ConfirmedFailure bool            `json:"confirmedFailure"`
				ImageGenerations int             `json:"imageGenerations"`
				StartQueue       bool            `json:"startQueue"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			ref, err := parseOrderRef(p.Order)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+ref+"/diagnostics/retry", map[string]any{
				"action":                   "retry_flow",
				"taskId":                   p.TaskID,
				"expectedRevision":         p.ExpectedRevision,
				"requestId":                p.RequestID,
				"confirmedFailure":         p.ConfirmedFailure,
				"approve":                  true,
				"expectedImageGenerations": p.ImageGenerations,
				"startQueue":               p.StartQueue,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})
}
