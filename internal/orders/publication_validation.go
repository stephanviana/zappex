package orders

import (
	"strings"
	"zappex/internal/library"
	"zappex/internal/security"
)

func validatePublicationStructure(order Summary, pub OrderPublication, plan []VariationPlanItem) error {
	if len(pub.Products) != len(order.ProductItems) {
		return security.BadRequest("Quantidade de produtos difere do pedido.")
	}
	seenProducts := make(map[string]struct{}, len(pub.Products))
	seenVariations := make(map[string]struct{}, len(plan))
	for _, pProd := range pub.Products {
		if _, dup := seenProducts[pProd.ID]; dup {
			return security.BadRequest("Produto duplicado na publicação.")
		}
		seenProducts[pProd.ID] = struct{}{}
		expected := countProductVariations(plan, pProd.ID)
		if len(pProd.Variations) != expected {
			return security.BadRequest("Quantidade de variações publicada difere do pedido.")
		}
		for _, pVar := range pProd.Variations {
			if _, dup := seenVariations[pVar.ID]; dup {
				return security.BadRequest("Variação duplicada na publicação.")
			}
			seenVariations[pVar.ID] = struct{}{}
		}
	}
	return nil
}

func validateProductPreserveCopy(prod *OrderProduct, pProd PreparedProduct) error {
	copyByVideo := make(map[string]TakeCopy)
	for _, grp := range prod.Groups {
		if !library.IsCloneFormat(grp.Format) || grp.CloneMode != "preserve-copy" || grp.VideoReferenceID == "" {
			continue
		}
	}
	for _, pVar := range pProd.Variations {
		if !library.IsCloneFormat(pVar.Format) || pVar.CloneVideo == nil || pVar.CloneVideo.Mode != "preserve-copy" {
			continue
		}
		cv := pVar.CloneVideo
		if cv.Transcript == nil || strings.TrimSpace(cv.Analysis) == "" {
			return security.BadRequest("Clonagem preserve-copy exige transcript e analysis.")
		}
		if normalizeCopy(pVar.Copy.Hook) == "" || normalizeCopy(pVar.Copy.Body) == "" || normalizeCopy(pVar.Copy.CTA) == "" {
			return security.BadRequest("A copy de preserve-copy não pode ficar vazia.")
		}
		if pVar.Copy.Hook != cv.Transcript.Hook ||
			pVar.Copy.Body != cv.Transcript.Body ||
			pVar.Copy.CTA != cv.Transcript.CTA {
			return security.BadRequest("Na clonagem preserve-copy, a copy dos 3 takes deve coincidir com o transcript conferido.")
		}
		if prev, seen := copyByVideo[cv.MaterialID]; seen {
			if prev.Hook != pVar.Copy.Hook ||
				prev.Body != pVar.Copy.Body ||
				prev.CTA != pVar.Copy.CTA {
				return security.BadRequest("Na clonagem preserve-copy, a copy deve ser idêntica entre variações do mesmo vídeo.")
			}
		} else {
			copyByVideo[cv.MaterialID] = pVar.Copy
		}
	}
	return nil
}
