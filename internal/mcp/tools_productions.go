package mcp

import (
	"context"
	"encoding/json"
)

func registerProductionTools(srv *StdioServer, api *AgentClient) {
	srv.RegisterTool(ToolDef{Name: "flashflow_import_material", Description: "Importa um arquivo do computador local pelo caminho absoluto e retorna o materialId para referência de produção. Imagens/documentos até 8 MB e MP4 até 64 MB.",
		InputSchema: schemaObject([]string{"path"}, map[string]any{"path": map[string]any{"type": "string"}}),
		Handler: func(ctx context.Context, raw json.RawMessage) (CallResult, error) {
			var input struct {
				Path string `json:"path"`
			}
			if err := json.Unmarshal(raw, &input); err != nil {
				return CallResult{}, err
			}
			out, err := api.importMaterial(ctx, input.Path)
			if err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		}})

	srv.RegisterTool(ToolDef{Name: "flashflow_creative_context", Description: "Obtém as instruções criativas externas e seu hash. Leia os arquivos antes de criar prompts. A biblioteca é contexto para o agente e não autoriza execução.",
		InputSchema: schemaObject(nil, nil), Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, _ json.RawMessage) (CallResult, error) {
			var out any
			if err := api.GetJSON(ctx, "/manage/creative-context", &out); err != nil {
				return CallResult{}, err
			}
			return jsonResult(out), nil
		}})

	srv.RegisterTool(ToolDef{
		Name:        "flashflow_create_production",
		Description: "Registra um plano imutável com prompts finais, referência importada e até 18 cenas. Não gera mídia. Consulte Creative Rules antes de criar os prompts. Para executar use flashflow_approve com number igual ao UUID retornado e autorização explícita, depois flashflow_wait_order.",
		InputSchema: schemaObject([]string{"production"}, map[string]any{
			"production": map[string]any{"type": "object", "required": []string{"id", "name", "referenceId", "scenes"}, "properties": map[string]any{
				"id": map[string]any{"type": "string", "format": "uuid"}, "name": map[string]any{"type": "string"},
				"contextHash": map[string]any{"type": "string", "description": "SHA-256 retornado por flashflow_creative_context, opcional para rastreio."},
				"referenceId": map[string]any{"type": "string", "format": "uuid"},
				"imageModel":  map[string]any{"type": "string"}, "videoModel": map[string]any{"type": "string"},
				"scenes": map[string]any{"type": "array", "minItems": 1, "maxItems": 18, "items": map[string]any{"type": "object",
					"required": []string{"id", "name", "videoPrompt"}, "properties": map[string]any{
						"id": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}, "imagePrompt": map[string]any{"type": "string"},
						"reuseImageFrom": map[string]any{"type": "string", "description": "ID de uma cena geradora anterior. Omitir imagePrompt nesta cena."},
						"videoPrompt":    map[string]any{"type": "string"}, "copy": map[string]any{"type": "string"}}}}}}}),
		Handler: func(ctx context.Context, raw json.RawMessage) (CallResult, error) {
			var input struct {
				Production json.RawMessage `json:"production"`
			}
			if err := json.Unmarshal(raw, &input); err != nil {
				return CallResult{}, err
			}
			var result any
			if err := api.PostJSON(ctx, "/manage/productions", input.Production, &result); err != nil {
				return CallResult{}, err
			}
			return jsonResult(result), nil
		}})
	srv.RegisterTool(ToolDef{Name: "flashflow_list_videos", Description: "Consulta dados dos MP4s confirmados, modelos, prompts, tentativas e disponibilidade local. Sem carregar vídeos.",
		InputSchema: schemaObject(nil, nil), Annotations: &ToolAnnotations{ReadOnlyHint: boolPtr(true)},
		Handler: func(ctx context.Context, _ json.RawMessage) (CallResult, error) {
			var result any
			if err := api.GetJSON(ctx, "/manage/videos", &result); err != nil {
				return CallResult{}, err
			}
			return jsonResult(result), nil
		}})
}
