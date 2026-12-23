package orders

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"flashflow/internal/batches"
	"flashflow/internal/materials"
)

var (
	whitespacePattern = regexp.MustCompile(`\s+`)
	sceneIDPattern    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)
	extByMIME         = map[string]string{
		"image/jpeg":       "jpg",
		"image/png":        "png",
		"image/webp":       "webp",
		"video/mp4":        "mp4",
		"application/pdf":  "pdf",
		"text/plain":       "txt",
		"text/markdown":    "md",
		"application/json": "json",
	}
)

// MaterialFilename preserves the stable <id>.<ext> names used by recorded materials.
func MaterialFilename(mat materials.Material) string {
	if ext, ok := extByMIME[mat.MIME]; ok {
		return mat.ID + "." + ext
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(mat.Name)), ".")
	if ext == "" {
		return mat.ID + ".bin"
	}
	return mat.ID + "." + ext
}

// PlanVariations expands all product groups into deterministic variation entries.
func PlanVariations(order Summary) ([]VariationPlanItem, error) {
	if len(order.capturedPlan) > 0 {
		return append([]VariationPlanItem(nil), order.capturedPlan...), nil
	}
	plan := make([]VariationPlanItem, 0)
	for _, product := range order.ProductItems {
		counters := make(map[string]int)
		for _, group := range product.Groups {
			for i := 0; i < group.Count; i++ {
				counters[group.Format]++
				seq := counters[group.Format]
				varID, err := batches.StableImportID([]string{
					"flow-order-variation-v1",
					order.ID,
					product.ID,
					group.ID,
					fmt.Sprintf("%d", i+1),
				})
				if err != nil {
					return nil, err
				}
				label := group.Format
				plan = append(plan, VariationPlanItem{
					ID:               varID,
					ProductID:        product.ID,
					Name:             fmt.Sprintf("%s #%d", label, seq),
					Format:           group.Format,
					VideoReferenceID: group.VideoReferenceID,
					CloneMode:        group.CloneMode,
				})
			}
		}
	}
	return plan, nil
}

type compiledTake struct {
	variationID string
	refMaterial materials.Material
	importTake  batches.ImportTake
}
