package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/orders"
)

// CheckoutResult matches the payload returned by flow_checkout.
type CheckoutResult struct {
	Number          int                        `json:"number"`
	LeaseID         string                     `json:"leaseId"`
	Order           orders.Summary             `json:"order"`
	VariationPlan   []orders.VariationPlanItem `json:"variationPlan"`
	Preparation     map[string]any             `json:"preparation"`
	Directory       string                     `json:"directory"`
	ExpiresAt       int64                      `json:"expiresAt"`
	Context         orders.LibraryContext      `json:"context"`
	Materials       []WorkspaceMaterial        `json:"materials"`
	PreparationFile string                     `json:"preparationFile"`
}

// WorkspaceMaterial enriches a Material entry with its verified local disk path.
type WorkspaceMaterial struct {
	materials.Material
	Path string `json:"path"`
}

// OrderWorkspace returns the cycle-isolated workspace folder for an order.
func OrderWorkspace(baseDir string, order orders.Summary) string {
	if order.Cycle > 0 {
		return filepath.Join(baseDir, order.ID)
	}
	return baseDir
}

// Checkout acquires or renews the lease, writes instructions and verified materials locally,
// and prepares the blank/previous preparacao.json draft for authoring.
func Checkout(ctx context.Context, api *AgentClient, number, worker, baseDir string, revise bool) (CheckoutResult, error) {
	if err := api.RequireContract(ctx); err != nil {
		return CheckoutResult{}, err
	}
	var orderInfo struct {
		Order         orders.Summary             `json:"order"`
		VariationPlan []orders.VariationPlanItem `json:"variationPlan"`
	}
	if err := api.GetJSON(ctx, "/manage/orders/"+number, &orderInfo); err != nil {
		return CheckoutResult{}, err
	}
	dir := OrderWorkspace(baseDir, orderInfo.Order)

	type storedLease struct {
		LeaseID string         `json:"leaseId"`
		Order   orders.Summary `json:"order"`
	}
	var existingLease *storedLease
	if raw, err := os.ReadFile(filepath.Join(dir, "pedido.json")); err == nil {
		var tmp storedLease
		if json.Unmarshal(raw, &tmp) == nil && tmp.Order.ID == orderInfo.Order.ID {
			existingLease = &tmp
		}
	}

	var lease storedLease
	if existingLease != nil && orderInfo.Order.State == "preparing" {
		var updated orders.Summary
		if err := api.PostJSON(ctx, "/manage/orders/"+orderInfo.Order.ID+"/heartbeat", map[string]string{
			"leaseId": existingLease.LeaseID,
		}, &updated); err != nil {
			return CheckoutResult{}, err
		}
		lease = storedLease{LeaseID: existingLease.LeaseID, Order: updated}
	} else {
		if err := api.PostJSON(ctx, "/manage/orders/"+orderInfo.Order.ID+"/claim", map[string]any{
			"worker": worker,
			"revise": revise,
		}, &lease); err != nil {
			return CheckoutResult{}, err
		}
	}

	var libCtx orders.LibraryContext
	if err := api.PostJSON(ctx, "/manage/orders/"+orderInfo.Order.ID+"/context", map[string]string{
		"leaseId": lease.LeaseID,
	}, &libCtx); err != nil {
		return CheckoutResult{}, err
	}

	if err := writeJSONFile(filepath.Join(dir, "pedido.json"), map[string]any{
		"leaseId":         lease.LeaseID,
		"order":           lease.Order,
		"variationPlan":   orderInfo.VariationPlan,
		"libraryRevision": libCtx.Revision,
	}); err != nil {
		return CheckoutResult{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, "contexto.json"), libCtx); err != nil {
		return CheckoutResult{}, err
	}
	if err := writeWorkspaceMaterials(ctx, api, orderInfo.Order, libCtx, dir); err != nil {
		return CheckoutResult{}, err
	}

	draftProds, err := buildDraftProducts(orderInfo.Order, orderInfo.VariationPlan, libCtx.Formats)
	if err != nil {
		return CheckoutResult{}, err
	}
	prepFile := filepath.Join(dir, "preparacao.json")
	var prevPrep map[string]any
	if raw, err := os.ReadFile(prepFile); err == nil {
		_ = json.Unmarshal(raw, &prevPrep)
	}
	prep := map[string]any{
		"products": draftProds,
	}
	if existingLease != nil && prevPrep != nil {
		prep = prevPrep
	}
	prep["leaseId"] = lease.LeaseID
	prep["libraryRevision"] = libCtx.Revision
	if err := writeJSONFile(prepFile, prep); err != nil {
		return CheckoutResult{}, err
	}

	wsMats := make([]WorkspaceMaterial, 0, len(orderInfo.Order.Materials))
	for _, m := range orderInfo.Order.Materials {
		wsMats = append(wsMats, WorkspaceMaterial{
			Material: m,
			Path:     filepath.Join(dir, orders.MaterialFilename(m)),
		})
	}
	var expiresAt int64
	if lease.Order.Lease != nil {
		expiresAt = lease.Order.Lease.ExpiresAt
	}
	return CheckoutResult{
		Number:          lease.Order.Number,
		LeaseID:         lease.LeaseID,
		Order:           lease.Order,
		VariationPlan:   orderInfo.VariationPlan,
		Preparation:     prep,
		Directory:       dir,
		ExpiresAt:       expiresAt,
		Context:         libCtx,
		Materials:       wsMats,
		PreparationFile: prepFile,
	}, nil
}

// PublishWorkspace uploads preparacao.json from dir to POST /manage/orders/:id/prepare.
func PublishWorkspace(ctx context.Context, api *AgentClient, dir string, execution *orders.OrderExecutionInput) (orders.Summary, error) {
	if err := api.RequireContract(ctx); err != nil {
		return orders.Summary{}, err
	}
	rawLease, err := os.ReadFile(filepath.Join(dir, "pedido.json"))
	if err != nil {
		return orders.Summary{}, errors.New("Faça a reserva do pedido antes de publicar.")
	}
	var lease struct {
		Order orders.Summary `json:"order"`
	}
	if err := json.Unmarshal(rawLease, &lease); err != nil || lease.Order.ID == "" {
		return orders.Summary{}, errors.New("Arquivo pedido.json inválido.")
	}

	rawPrep, err := os.ReadFile(filepath.Join(dir, "preparacao.json"))
	if err != nil {
		return orders.Summary{}, errors.New("Preparação não encontrada (preparacao.json).")
	}
	var pub orders.OrderPublication
	if err := json.Unmarshal(rawPrep, &pub); err != nil {
		return orders.Summary{}, errors.New("Arquivo preparacao.json inválido.")
	}
	pub.Execution = execution

	var out orders.Summary
	if err := api.PostJSON(ctx, "/manage/orders/"+lease.Order.ID+"/prepare", pub, &out); err != nil {
		return orders.Summary{}, err
	}
	return out, nil
}

func writeWorkspaceMaterials(ctx context.Context, api *AgentClient, order orders.Summary, libCtx orders.LibraryContext, dir string) error {
	cleanDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for _, instr := range libCtx.Instructions {
		if !library.IsInstructionPath(instr.Path) {
			return errors.New("Caminho de instrução inválido.")
		}
		target := filepath.Join(cleanDir, filepath.FromSlash(instr.Path))
		rel, err := filepath.Rel(cleanDir, target)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return errors.New("Caminho de instrução fora do workspace.")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(instr.Text), 0o600); err != nil {
			return err
		}
	}
	for _, mat := range order.Materials {
		bytes, err := api.GetBytes(ctx, "/manage/materials/"+mat.ID)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(bytes)
		if int64(len(bytes)) != mat.Size || hex.EncodeToString(sum[:]) != mat.SHA256 {
			return errors.New("Material recebido difere do arquivo registrado.")
		}
		if err := os.WriteFile(filepath.Join(cleanDir, orders.MaterialFilename(mat)), bytes, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func buildDraftProducts(order orders.Summary, plan []orders.VariationPlanItem, defs []library.CatalogueEntry) ([]orders.PreparedProduct, error) {
	defByID := make(map[string]library.CatalogueEntry, len(defs))
	for _, d := range defs {
		defByID[d.ID] = d
	}
	out := make([]orders.PreparedProduct, 0, len(order.ProductItems))
	for _, prod := range order.ProductItems {
		vars := []orders.PreparedVariation{}
		for _, v := range plan {
			if v.ProductID != prod.ID {
				continue
			}
			pv := orders.PreparedVariation{
				ID:     v.ID,
				Name:   v.Name,
				Format: v.Format,
				Copy:   orders.TakeCopy{},
			}
			if v.Format == "clone" {
				mode := v.CloneMode
				if mode == "" {
					mode = orders.DefaultCloneMode
				}
				if v.VideoReferenceID != "" {
					cv := &orders.CloneVideoPlan{
						MaterialID: v.VideoReferenceID,
						Mode:       mode,
						ScenePlan:  &orders.CloneScenePlan{Scenes: []orders.CloneScene{}},
					}
					if mode == "preserve-copy" {
						cv.Transcript = &orders.TakeCopy{}
					}
					pv.CloneVideo = cv
				}
			} else {
				def, ok := defByID[v.Format]
				var srcs *library.TakeImageSources
				if ok {
					srcs = &def.ImageSources
				} else if leg, lok := library.LegacyFormatDefinition(v.Format); lok {
					srcs = &leg.Images
				}
				if srcs == nil {
					return nil, errors.New("Formato sem definição capturada: " + v.Format)
				}
				pv.ImageSources = srcs
				blank := &orders.CreativeImage{AspectRatio: "9:16"}
				pv.HookImage = blank
				if srcs.Body == "body" {
					pv.PresenterImage = &orders.CreativeImage{AspectRatio: "9:16"}
				}
				if srcs.CTA == "cta" {
					pv.CTAImage = &orders.CreativeImage{AspectRatio: "9:16"}
				}
			}
			vars = append(vars, pv)
		}
		out = append(out, orders.PreparedProduct{ID: prod.ID, Variations: vars})
	}
	return out, nil
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o600)
}
