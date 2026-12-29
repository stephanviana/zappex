package mcp

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"testing"
	"zappex/internal/library"
	"zappex/internal/orders"
)

func createPanelFixture(t *testing.T, ctx context.Context, rpc *stdioRPCClient, url, rules, id, reference string, sizes ...int) map[string]any {
	t.Helper()
	if err := library.WriteDraft(rules, map[string]string{"base.md": "Escreva prompts finais.", "formatos/inedito.md": "# Novo formato\nUma imagem, três vídeos."}); err != nil {
		t.Fatal(err)
	}
	api, err := NewAgentClient(url)
	if err != nil {
		t.Fatal(err)
	}
	product := uuid.NewString()
	format := "personal/inedito"
	if len(sizes) > 0 && sizes[0] == 1 {
		format = "inedito"
	}
	draft := orders.OrderDraft{ID: id, Name: "Painel Markdown", Products: []orders.OrderProduct{{ID: product, Name: "Produto", ReferenceID: reference, Materials: []string{reference}, Groups: []orders.OrderGroup{{ID: uuid.NewString(), Format: format, Count: 1}}}}}
	var result any
	if err := api.PostJSON(ctx, "/manage/orders", draft, &result); err != nil {
		t.Fatal(err)
	}
	checked := rpc.callTool("zappex_checkout", map[string]any{"number": id})
	var checkout CheckoutResult
	raw := checked["content"].([]any)[0].(map[string]any)["text"].(string)
	if err := json.Unmarshal([]byte(raw), &checkout); err != nil || len(checkout.VariationPlan) != 1 {
		t.Fatal(checked, err)
	}
	variation := checkout.VariationPlan[0]
	if variation.Format != format {
		t.Fatal("format identity changed", variation.Format, format)
	}
	pub := orders.OrderPublication{LeaseID: checkout.LeaseID, LibraryRevision: checkout.Context.Revision, Products: []orders.PreparedProduct{{ID: product, Variations: []orders.PreparedVariation{{ID: variation.ID, Format: variation.Format, Name: variation.Name, Scenes: []orders.Scene{
		{ID: "hook", ImagePrompt: "Synthetic image prompt", Copy: "Gancho", VideoPrompt: "Synthetic video prompt Gancho"},
		{ID: "body", ReuseImageFrom: "hook", Copy: "Body", VideoPrompt: "Synthetic video prompt Body"},
		{ID: "cta", ReuseImageFrom: "hook", Copy: "CTA", VideoPrompt: "Synthetic video prompt CTA"},
	}}}}}}
	if len(sizes) > 0 && sizes[0] == 1 {
		pub.Products[0].Variations[0].Scenes = []orders.Scene{{ID: "produto", Name: "Produto", ImagePrompt: "Synthetic image prompt", VideoPrompt: "Som ambiente. Sem fala ou narração."}}
	}
	return rpc.callTool("zappex_publish", map[string]any{"number": id, "preparation": pub, "execute": false})
}
