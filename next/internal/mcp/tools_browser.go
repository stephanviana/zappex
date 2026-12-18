package mcp

import (
	"context"
	"encoding/json"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/flowexec"
	"github.com/google/uuid"
)

func registerBrowserTools(srv *StdioServer, runtime *flowexec.Runtime, api *AgentClient) {
	register := func(name, description string, properties map[string]any, required []string, readOnly bool, handler func(context.Context, json.RawMessage) (any, error)) {
		srv.RegisterTool(ToolDef{Name: "flashflow_browser_" + name, Description: description, InputSchema: schemaObject(required, properties), Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(readOnly)}, Handler: func(ctx context.Context, raw json.RawMessage) (CallResult, error) {
			out, err := handler(ctx, raw)
			if err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		}})
	}
	register("status", "Consulta a sessão existente sem abrir Chrome nem gerar mídia.", nil, nil, true, func(ctx context.Context, _ json.RawMessage) (any, error) { return runtime.Status(ctx) })
	register("login", "Abre Chrome comum para login manual. Feche essa janela antes de conectar.", nil, nil, false, func(ctx context.Context, _ json.RawMessage) (any, error) { return runtime.Login(ctx) })
	register("connect", "Conecta o perfil dedicado depois do login manual. Não inicia gerações.", nil, nil, false, func(ctx context.Context, _ json.RawMessage) (any, error) { return runtime.Connect(ctx) })
	register("pair", "Solicita pareamento P-256 a confirmar explicitamente no painel.", nil, nil, false, func(ctx context.Context, _ json.RawMessage) (any, error) { return runtime.Pair(ctx) })
	register("start_worker", "Conecta o executor Go para receber apenas takes imutáveis já autorizados. Preserva a pausa e o worker já conectado pelo desktop.", nil, nil, false, func(ctx context.Context, _ json.RawMessage) (any, error) {
		connected, err := connectedNativeWorker(ctx, api, runtime)
		if err != nil {
			return nil, err
		}
		if connected.Running {
			return connected, nil
		}
		return runtime.Start(ctx)
	})
	register("executor_status", "Consulta o estado do worker e as conexões do aplicativo sem criar identidade nem executar pedidos.", nil, nil, true, func(ctx context.Context, _ json.RawMessage) (any, error) {
		return connectedNativeWorker(ctx, api, runtime)
	})
	register("pause_worker", "Pausa novos takes, preservando a geração já enviada.", nil, nil, false, func(ctx context.Context, _ json.RawMessage) (any, error) { return runtime.Pause(ctx) })
	register("recover_download", "Consome autorização de recuperação e confirma o MP4 pelo Chrome. Não gera imagem nem vídeo.", map[string]any{"recoveryId": map[string]any{"type": "string", "format": "uuid"}}, []string{"recoveryId"}, false, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var args struct {
			RecoveryID string `json:"recoveryId"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		return runtime.RecoverDownload(ctx, args.RecoveryID)
	})
	projectProperty := map[string]any{"projectId": map[string]any{"type": "string", "format": "uuid"}}
	register("open_project", "Abre projeto existente na mesma aba, preservando rascunhos e gerações em andamento.", projectProperty, []string{"projectId"}, false, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var args struct {
			ProjectID string `json:"projectId"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		if _, err := uuid.Parse(args.ProjectID); err != nil {
			return nil, err
		}
		var out browser.SessionSnapshot
		err := runtime.WithPage(ctx, false, func(page *browser.PageSession) error {
			var e error
			out, e = browser.OpenExistingProject(ctx, page, args.ProjectID)
			return e
		})
		return out, err
	})
	register("models", "Lê catálogo de modelos por RPC na home ou no projeto aberto, sem alterar a página.", projectProperty, nil, true, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var args struct {
			ProjectID *string `json:"projectId"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		if args.ProjectID != nil {
			if _, err := uuid.Parse(*args.ProjectID); err != nil {
				return nil, err
			}
		}
		var out *flowexec.FlowModelCatalog
		err := runtime.WithPage(ctx, false, func(page *browser.PageSession) error {
			if args.ProjectID != nil {
				if _, err := browser.RequireCurrentProject(ctx, page, *args.ProjectID); err != nil {
					return err
				}
			}
			var e error
			out, e = flowexec.ReadModelCatalog(ctx, page)
			return e
		})
		return out, err
	})
	for _, name := range []string{"assets", "find_image"} {
		required := []string{"projectId"}
		if name == "find_image" {
			required = append(required, "mediaId")
		}
		register(name, "Consulta mídias por ID e projeto, priorizando RPC. Sem geração de fallback.", map[string]any{"projectId": projectProperty["projectId"], "mediaId": map[string]any{"type": "string"}, "scope": map[string]any{"type": "string", "enum": []string{"project", "current-view"}}, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 200}, "maxScrolls": map[string]any{"type": "integer", "minimum": 0, "maximum": 40}}, required, true, func(ctx context.Context, raw json.RawMessage) (any, error) {
			var args struct {
				ProjectID  string `json:"projectId"`
				MediaID    string `json:"mediaId"`
				Scope      string `json:"scope"`
				Limit      int    `json:"limit"`
				MaxScrolls int    `json:"maxScrolls"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			if _, err := uuid.Parse(args.ProjectID); err != nil {
				return nil, err
			}
			var out flowexec.AssetListing
			err := runtime.WithPage(ctx, false, func(page *browser.PageSession) error {
				var e error
				out, e = flowexec.InspectAssets(ctx, page, args.ProjectID, args.Scope, args.MediaID, args.Limit, args.MaxScrolls)
				return e
			})
			if err != nil {
				return nil, err
			}
			if name == "find_image" {
				image, e := flowexec.FindExistingImage(out, args.MediaID)
				return map[string]any{"projectId": args.ProjectID, "image": image}, e
			}
			return out, nil
		})
	}
}
