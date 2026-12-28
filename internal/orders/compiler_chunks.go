package orders

import (
	"fmt"
	"slices"
	"strings"

	"flashflow/internal/batches"
	"flashflow/internal/materials"
)

func chunkTakesIntoCommands(
	order Summary,
	clientID string,
	approvedAt int64,
	allTakes []compiledTake,
	_ map[string]materials.Material,
) ([]batches.DispatchCommand, error) {
	// Keep each variation intact so shared images stay in the same project.
	const maxTakes = MaxTakesPerDispatch
	var commands []batches.DispatchCommand
	for start := 0; start < len(allTakes); {
		end := start
		for end < len(allTakes) {
			next := end + 1
			for next < len(allTakes) && allTakes[next].variationID == allTakes[end].variationID {
				next++
			}
			if next-end > maxTakes {
				return nil, fmt.Errorf("uma variação excede o limite de %d takes", maxTakes)
			}
			if next-start > maxTakes {
				break
			}
			end = next
		}
		slice := allTakes[start:end]
		groupIdx := len(commands) + 1

		manifestID, err := batches.StableImportID([]string{
			"flow-order-manifest-v1",
			order.ID,
			fmt.Sprintf("%d", groupIdx),
		})
		if err != nil {
			return nil, err
		}
		tasks := make([]batches.ImportTake, 0, len(slice))
		refsMap := make(map[string]batches.ApprovedReference)
		for _, item := range slice {
			tasks = append(tasks, item.importTake)
			refsMap[item.importTake.Reference] = batches.ApprovedReference{
				Path:   item.importTake.Reference,
				SHA256: item.refMaterial.SHA256,
				Size:   item.refMaterial.Size,
			}
		}
		refs := make([]batches.ApprovedReference, 0, len(refsMap))
		for _, r := range refsMap {
			refs = append(refs, r)
		}
		slices.SortFunc(refs, func(a, b batches.ApprovedReference) int {
			return strings.Compare(a.Path, b.Path)
		})

		cmd, err := makeCommand(order, clientID, approvedAt, groupIdx, batches.ImportManifest{Version: 1, ID: manifestID, Tasks: tasks}, refs)
		if err != nil {
			return nil, err
		}
		commands = append(commands, cmd)
		start = end
	}
	return commands, nil
}

func makeCommand(order Summary, clientID string, approvedAt int64, groupIdx int, manifest batches.ImportManifest, refs []batches.ApprovedReference) (batches.DispatchCommand, error) {
	dispatchID, err := batches.StableImportID([]string{"flow-order-dispatch-v1", order.ID, fmt.Sprint(groupIdx)})
	if err != nil {
		return batches.DispatchCommand{}, err
	}
	images := 0
	for _, take := range manifest.Tasks {
		if take.ReuseImageFrom == "" {
			images++
		}
	}
	return batches.DispatchCommand{
		Version: 1, ID: dispatchID, ClientID: clientID, Name: clampText(fmt.Sprintf("Pedido #%d · %s (G%d)", order.Number, order.Name, groupIdx), 120),
		Source: "managed", Manifest: manifest, References: refs,
		Authorization: batches.DispatchAuthorization{ApprovedAt: approvedAt, ExpiresAt: approvedAt + AuthTTLMs, ImageGenerations: images, VideoGenerations: len(manifest.Tasks)},
	}, nil
}

func normalizeCopy(s string) string {
	return strings.TrimSpace(whitespacePattern.ReplaceAllString(s, " "))
}

func clampText(s string, maxLen int) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) <= maxLen {
		return trimmed
	}
	for maxLen > 0 && trimmed[maxLen]&0xc0 == 0x80 {
		maxLen--
	}
	return trimmed[:maxLen]
}

func findOrderProduct(products []OrderProduct, id string) *OrderProduct {
	for i := range products {
		if products[i].ID == id {
			return &products[i]
		}
	}
	return nil
}

func findPlannedVariation(plan []VariationPlanItem, productID, variationID string) *VariationPlanItem {
	for i := range plan {
		if plan[i].ProductID == productID && plan[i].ID == variationID {
			return &plan[i]
		}
	}
	return nil
}

func countProductVariations(plan []VariationPlanItem, productID string) int {
	n := 0
	for _, item := range plan {
		if item.ProductID == productID {
			n++
		}
	}
	return n
}
