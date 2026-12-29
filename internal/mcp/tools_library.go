package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

func registerLibraryAndDispatchTools(srv *StdioServer, api *AgentClient) {
	srv.RegisterTool(ToolDef{
		Name:        "zappex_status",
		Description: "Consulta extensões/executores autorizados, conexão e contrato ativo da aplicação.",
		InputSchema: schemaObject(nil, map[string]any{}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, _ json.RawMessage) (CallResult, error) {
			var runtimeInfo, connInfo any
			if err := api.GetJSON(ctx, "/manage/agent/capabilities", &runtimeInfo); err != nil {
				return CallResult{}, err
			}
			if err := api.GetJSON(ctx, "/manage/status", &connInfo); err != nil {
				return CallResult{}, err
			}
			return jsonResult(map[string]any{"runtime": runtimeInfo, "connection": connInfo}), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "zappex_library_status",
		Description: "Consulta o catálogo de instruções oficiais e pessoais, origens, hash e problemas.",
		InputSchema: schemaObject(nil, map[string]any{}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, _ json.RawMessage) (CallResult, error) {
			var out any
			if err := api.GetJSON(ctx, "/manage/library", &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "zappex_library_read",
		Description: "Lê um arquivo da biblioteca criativa local ou de uma captura (revision).",
		InputSchema: schemaObject(nil, map[string]any{
			"path":     map[string]any{"type": "string"},
			"revision": map[string]any{"type": "string"},
		}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var body any = map[string]any{}
			if len(args) > 0 {
				_ = json.Unmarshal(args, &body)
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/library/file", body, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "zappex_library_save",
		Description: "Grava na biblioteca pessoal com o draftHash do catálogo. Os formatos pessoais coexistem com os oficiais. Use formatos/personal/<id>.md para editar uma cópia pessoal. Capturas anteriores são preservadas.",
		InputSchema: schemaObject([]string{"text", "expectedDraftHash"}, map[string]any{
			"path":              map[string]any{"type": "string"},
			"text":              map[string]any{"type": "string"},
			"expectedDraftHash": map[string]any{"type": "string"},
		}),
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var body any
			if err := json.Unmarshal(args, &body); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/library/save", body, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "zappex_review_dispatch",
		Description: "Revisa um grupo de despacho bloqueado, pendente ou finalizado sem reenviar.",
		InputSchema: schemaObject([]string{"number", "dispatchId"}, map[string]any{
			"number":     schemaOrderRef(),
			"dispatchId": map[string]any{"type": "string"},
		}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number     json.RawMessage `json:"number"`
				DispatchID string          `json:"dispatchId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.GetJSON(ctx, fmt.Sprintf("/manage/orders/%s/dispatches/%s/review", num, p.DispatchID), &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "zappex_resume_dispatch",
		Description: "Retoma somente um grupo comprovadamente não enviado antes da criação do projeto após autorização explícita.",
		InputSchema: schemaObject([]string{"number", "dispatchId", "reviewHash", "preparationHash", "userAuthorized"}, map[string]any{
			"number":          schemaOrderRef(),
			"dispatchId":      map[string]any{"type": "string"},
			"reviewHash":      map[string]any{"type": "string"},
			"preparationHash": map[string]any{"type": "string"},
			"userAuthorized":  map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number          json.RawMessage `json:"number"`
				DispatchID      string          `json:"dispatchId"`
				ReviewHash      string          `json:"reviewHash"`
				PreparationHash string          `json:"preparationHash"`
				UserAuthorized  bool            `json:"userAuthorized"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, fmt.Sprintf("/manage/orders/%s/dispatches/%s/resume", num, p.DispatchID), map[string]any{
				"reviewHash":      p.ReviewHash,
				"preparationHash": p.PreparationHash,
				"userAuthorized":  p.UserAuthorized,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterResource(ResourceDef{
		URI:         "zappex://library/status",
		Name:        "biblioteca",
		Description: "Estado e histórico da biblioteca criativa",
		MIMEType:    "application/json",
		Read: func(ctx context.Context) (ResourcePayload, error) {
			var status any
			if err := api.GetJSON(ctx, "/manage/library", &status); err != nil {
				return ResourcePayload{}, err
			}
			raw, _ := json.Marshal(status)
			return ResourcePayload{
				URI:      "zappex://library/status",
				MIMEType: "application/json",
				Text:     string(raw),
			}, nil
		},
	})
}

func schemaObject(required []string, props map[string]any) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	obj := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		obj["required"] = required
	}
	return obj
}

func schemaOrderRef() map[string]any {
	return map[string]any{
		"anyOf": []map[string]any{
			{"type": "integer", "minimum": 1},
			{"type": "string"},
		},
	}
}

func parseOrderRef(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", errors.New("número ou UUID do pedido obrigatório")
	}
	var asInt int
	if err := json.Unmarshal(raw, &asInt); err == nil && asInt > 0 {
		return strconv.Itoa(asInt), nil
	}
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		trimmed := strings.TrimSpace(asStr)
		if _, uErr := uuid.Parse(trimmed); uErr == nil {
			return trimmed, nil
		}
		if n, nErr := strconv.Atoi(trimmed); nErr == nil && n > 0 {
			return strconv.Itoa(n), nil
		}
	}
	return "", errors.New("informe um número inteiro positivo ou UUID válido de pedido")
}
