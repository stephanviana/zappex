package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"flow-batch-automator/desktop/internal/orders"
	"github.com/google/uuid"
)

func registerOrderTools(srv *StdioServer, api *AgentClient, defaultWorkspace string) {
	srv.RegisterTool(ToolDef{
		Name:        "flashflow_list_orders",
		Description: "Lista os pedidos ativos no painel, incluindo status, formatos e modelos selecionados.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"state": map[string]any{"type": "string"},
			},
		},
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				State string `json:"state"`
			}
			_ = json.Unmarshal(args, &p)
			var out struct {
				Orders []orders.Summary `json:"orders"`
			}
			if err := api.GetJSON(ctx, "/manage/orders", &out); err != nil {
				return CallResult{}, err
			}
			if p.State != "" && p.State != "all" {
				filtered := make([]orders.Summary, 0)
				for _, o := range out.Orders {
					if o.State == p.State {
						filtered = append(filtered, o)
					}
				}
				out.Orders = filtered
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_show_order",
		Description: "Consulta os detalhes completos, materiais e variationPlan de um pedido pelo número ou UUID.",
		InputSchema: schemaObject([]string{"number"}, map[string]any{"number": schemaOrderRef()}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number json.RawMessage `json:"number"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.GetJSON(ctx, "/manage/orders/"+num, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_checkout",
		Description: "Reserva o pedido, captura a biblioteca local, baixa materiais verificados e cria o rascunho preparacao.json no workspace.",
		InputSchema: schemaObject([]string{"number"}, map[string]any{
			"number":    schemaOrderRef(),
			"worker":    map[string]any{"type": "string", "default": "agente-mcp", "minLength": 1, "maxLength": 80},
			"revise":    map[string]any{"type": "boolean"},
			"workspace": map[string]any{"type": "string"},
		}),
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number    json.RawMessage `json:"number"`
				Worker    string          `json:"worker"`
				Revise    bool            `json:"revise"`
				Workspace string          `json:"workspace"`
			}
			p.Worker = "agente-mcp"
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			if strings.TrimSpace(p.Worker) == "" || len([]rune(p.Worker)) > 80 {
				return CallResult{}, errors.New("Informe um worker de 1 a 80 caracteres.")
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			ws := p.Workspace
			if ws == "" {
				ws = defaultWorkspace
			}
			res, err := Checkout(ctx, api, num, p.Worker, filepath.Join(ws, num), p.Revise)
			if err != nil {
				return CallResult{}, err
			}
			return jsonResult(res), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_renew",
		Description: "Renova a reserva (lease) de preparação de um pedido.",
		InputSchema: schemaObject([]string{"leaseId"}, map[string]any{
			"number":  schemaOrderRef(),
			"orderId": map[string]any{"type": "string", "format": "uuid"},
			"leaseId": map[string]any{"type": "string"},
		}),
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number  json.RawMessage `json:"number"`
				OrderID *string         `json:"orderId"`
				LeaseID string          `json:"leaseId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			if (p.OrderID != nil) == (len(p.Number) > 0) {
				return CallResult{}, errors.New("Informe orderId ou number para renovar a reserva.")
			}
			var num string
			if p.OrderID != nil {
				id, err := uuid.Parse(*p.OrderID)
				if err != nil {
					return CallResult{}, err
				}
				num = id.String()
			} else {
				ref, err := parseOrderRef(p.Number)
				if err != nil {
					return CallResult{}, err
				}
				num = ref
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+num+"/heartbeat", map[string]string{"leaseId": p.LeaseID}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_publish",
		Description: "Publica a preparação de um pedido e opcionalmente despacha imediatamente quando execute=true e userAuthorized=true.",
		InputSchema: schemaObject([]string{"number"}, map[string]any{
			"number":         schemaOrderRef(),
			"execute":        map[string]any{"type": "boolean"},
			"userAuthorized": map[string]any{"type": "boolean"},
			"clientId":       map[string]any{"type": "string"},
			"workspace":      map[string]any{"type": "string"},
			"preparation":    map[string]any{"type": "object"},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number         json.RawMessage          `json:"number"`
				Execute        bool                     `json:"execute"`
				UserAuthorized bool                     `json:"userAuthorized"`
				ClientID       string                   `json:"clientId"`
				Workspace      string                   `json:"workspace"`
				Preparation    *orders.OrderPublication `json:"preparation"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			if err := api.RequireContract(ctx); err != nil {
				return CallResult{}, err
			}
			var execInput *orders.OrderExecutionInput
			if p.Execute {
				if !p.UserAuthorized {
					return CallResult{}, errors.New("A execução exige userAuthorized=true.")
				}
				cid, err := api.SelectAuthorizedClient(ctx, p.ClientID)
				if err != nil {
					return CallResult{}, err
				}
				execInput = &orders.OrderExecutionInput{ClientID: cid, UserAuthorized: true}
			}

			var info struct {
				Order orders.Summary `json:"order"`
			}
			if err := api.GetJSON(ctx, "/manage/orders/"+num, &info); err != nil {
				return CallResult{}, err
			}
			if p.Preparation == nil {
				ws := p.Workspace
				if ws == "" {
					ws = defaultWorkspace
				}
				res, err := PublishWorkspace(ctx, api, OrderWorkspace(filepath.Join(ws, num), info.Order), execInput)
				if err != nil {
					return CallResult{}, err
				}
				return jsonResult(res), nil
			}
			p.Preparation.Execution = execInput
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+info.Order.ID+"/prepare", p.Preparation, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_read_material",
		Description: "Lê um material pertencente ao pedido como imagem, texto ou recurso binário verificado por SHA-256.",
		InputSchema: schemaObject([]string{"number", "materialId"}, map[string]any{
			"number":     schemaOrderRef(),
			"materialId": map[string]any{"type": "string"},
		}),
		Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number     json.RawMessage `json:"number"`
				MaterialID string          `json:"materialId"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			var info struct {
				Order orders.Summary `json:"order"`
			}
			if err := api.GetJSON(ctx, "/manage/orders/"+num, &info); err != nil {
				return CallResult{}, err
			}
			var foundMat *struct {
				ID, MIME, SHA256 string
				Size             int64
			}
			for _, m := range info.Order.Materials {
				if m.ID == p.MaterialID {
					foundMat = &struct {
						ID, MIME, SHA256 string
						Size             int64
					}{m.ID, m.MIME, m.SHA256, m.Size}
					break
				}
			}
			if foundMat == nil {
				return CallResult{}, errors.New("Material não pertence ao pedido.")
			}
			bytes, err := api.GetBytes(ctx, "/manage/materials/"+foundMat.ID)
			if err != nil {
				return CallResult{}, err
			}
			sum := sha256.Sum256(bytes)
			if int64(len(bytes)) != foundMat.Size || hex.EncodeToString(sum[:]) != foundMat.SHA256 {
				return CallResult{}, errors.New("Material recebido difere do arquivo registrado.")
			}
			if strings.HasPrefix(foundMat.MIME, "image/") {
				return CallResult{
					Content: []ToolContent{{
						Type: "image",
						MIME: foundMat.MIME,
						Data: base64.StdEncoding.EncodeToString(bytes),
					}},
				}, nil
			}
			if foundMat.MIME == "text/plain" || foundMat.MIME == "application/json" || foundMat.MIME == "text/markdown" {
				return CallResult{
					Content: []ToolContent{{Type: "text", Text: string(bytes)}},
				}, nil
			}
			return CallResult{
				Content: []ToolContent{{
					Type: "resource",
					Resource: &ResourcePayload{
						URI:      "flashflow://materials/" + foundMat.ID,
						MIMEType: foundMat.MIME,
						Blob:     base64.StdEncoding.EncodeToString(bytes),
					},
				}},
			}, nil
		},
	})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_approve",
		Description: "Executa uma preparação publicada quando autorizada pelo usuário (userAuthorized=true).",
		InputSchema: schemaObject([]string{"number", "userAuthorized"}, map[string]any{
			"number":         schemaOrderRef(),
			"clientId":       map[string]any{"type": "string"},
			"userAuthorized": map[string]any{"type": "boolean", "const": true},
		}),
		Annotations: &ToolAnnotations{DestructiveHint: boolPtr(true), IdempotentHint: boolPtr(true)},
		Handler: func(ctx context.Context, args json.RawMessage) (CallResult, error) {
			var p struct {
				Number         json.RawMessage `json:"number"`
				ClientID       string          `json:"clientId"`
				UserAuthorized bool            `json:"userAuthorized"`
			}
			if err := json.Unmarshal(args, &p); err != nil {
				return CallResult{}, err
			}
			if !p.UserAuthorized {
				return CallResult{}, errors.New("A execução exige userAuthorized=true.")
			}
			num, err := parseOrderRef(p.Number)
			if err != nil {
				return CallResult{}, err
			}
			if err := api.RequireContract(ctx); err != nil {
				return CallResult{}, err
			}
			cid, err := api.SelectAuthorizedClient(ctx, p.ClientID)
			if err != nil {
				return CallResult{}, err
			}
			var info struct {
				Order orders.Summary `json:"order"`
			}
			if err := api.GetJSON(ctx, "/manage/orders/"+num, &info); err != nil {
				return CallResult{}, err
			}
			var out any
			if err := api.PostJSON(ctx, "/manage/orders/"+info.Order.ID+"/approve", map[string]any{
				"approve":  true,
				"clientId": cid,
			}, &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		},
	})
}
