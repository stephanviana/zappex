package orders

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"flow-batch-automator/desktop/internal/library"
	"github.com/google/uuid"
)

var formatIDRegex = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

func isValidImageModel(id string) bool {
	for _, m := range ImageModels {
		if m.ID == id {
			return true
		}
	}
	return false
}

func isValidVideoModel(id string) bool {
	for _, m := range VideoModels {
		if m.ID == id {
			return true
		}
	}
	return false
}

func isValidCloneMode(mode string) bool {
	return mode == "adapt-format" || mode == "preserve-copy"
}

func ValidateAndNormalizeDraft(draft OrderDraft, catalogue []library.CatalogueEntry) (OrderDraft, error) {
	if _, err := uuid.Parse(draft.ID); err != nil {
		return OrderDraft{}, fmt.Errorf("identificador do pedido inválido")
	}
	draft.Name = strings.TrimSpace(draft.Name)
	if nameLen := utf8.RuneCountInString(draft.Name); nameLen < 1 || nameLen > 120 {
		return OrderDraft{}, fmt.Errorf("informe um nome do pedido com até 120 caracteres")
	}
	if draft.ImageModel != "" && !isValidImageModel(draft.ImageModel) {
		return OrderDraft{}, fmt.Errorf("modelo de imagem inválido")
	}
	if draft.VideoModel != "" && !isValidVideoModel(draft.VideoModel) {
		return OrderDraft{}, fmt.Errorf("modelo de vídeo inválido")
	}
	if len(draft.Products) < 1 || len(draft.Products) > MaxProductsPerOrder {
		return OrderDraft{}, fmt.Errorf("adicione entre 1 e %d produtos", MaxProductsPerOrder)
	}

	byFormat := make(map[string]library.CatalogueEntry, len(catalogue))
	for _, entry := range catalogue {
		byFormat[entry.ID] = entry
	}

	seenProducts := make(map[string]bool, len(draft.Products))
	totalVariations := 0
	normalizedProducts := make([]OrderProduct, 0, len(draft.Products))
	for _, product := range draft.Products {
		if _, err := uuid.Parse(product.ID); err != nil || seenProducts[product.ID] {
			return OrderDraft{}, fmt.Errorf("use produtos distintos com identificadores válidos")
		}
		seenProducts[product.ID] = true

		product.Name = strings.TrimSpace(product.Name)
		if n := utf8.RuneCountInString(product.Name); n < 1 || n > 120 {
			return OrderDraft{}, fmt.Errorf("informe o nome de cada produto (até 120 caracteres)")
		}
		if utf8.RuneCountInString(product.Information) > 8000 {
			return OrderDraft{}, fmt.Errorf("as informações do produto %s excedem 8000 caracteres", product.Name)
		}
		if len(product.Materials) < 1 || len(product.Materials) > MaxMaterialsPerProduct {
			return OrderDraft{}, fmt.Errorf("selecione de 1 a %d materiais para %s", MaxMaterialsPerProduct, product.Name)
		}
		if _, err := uuid.Parse(product.ReferenceID); err != nil {
			return OrderDraft{}, fmt.Errorf("referência principal inválida em %s", product.Name)
		}

		matSet := make(map[string]bool, len(product.Materials))
		for _, matID := range product.Materials {
			if _, err := uuid.Parse(matID); err != nil || matSet[matID] {
				return OrderDraft{}, fmt.Errorf("materiais, referência ou grupos incompatíveis")
			}
			matSet[matID] = true
		}
		if !matSet[product.ReferenceID] {
			return OrderDraft{}, fmt.Errorf("materiais, referência ou grupos incompatíveis")
		}

		if len(product.Groups) < 1 || len(product.Groups) > OrderGroupLimit {
			return OrderDraft{}, fmt.Errorf("adicione de 1 a %d grupos de formato em %s", OrderGroupLimit, product.Name)
		}
		groupSet := make(map[string]bool, len(product.Groups))
		normalizedGroups := make([]OrderGroup, 0, len(product.Groups))
		for _, group := range product.Groups {
			if _, err := uuid.Parse(group.ID); err != nil || groupSet[group.ID] {
				return OrderDraft{}, fmt.Errorf("materiais, referência ou grupos incompatíveis")
			}
			groupSet[group.ID] = true
			if len(group.Format) < 1 || len(group.Format) > 64 || !formatIDRegex.MatchString(group.Format) {
				return OrderDraft{}, fmt.Errorf("formato inválido: %s", group.Format)
			}
			if group.Count < 1 || group.Count > MaxVariationsPerGroup {
				return OrderDraft{}, fmt.Errorf("a quantidade de variações deve ficar entre 1 e %d", MaxVariationsPerGroup)
			}
			totalVariations += group.Count

			if group.Format != "clone" && group.CloneMode != "" {
				return OrderDraft{}, fmt.Errorf("cloneMode pertence somente aos grupos clone")
			}
			if group.Format == "clone" {
				if group.VideoReferenceID == "" || !matSet[group.VideoReferenceID] {
					return OrderDraft{}, fmt.Errorf("clonar formato exige um vídeo dos materiais deste produto")
				}
				if group.CloneMode != "" && !isValidCloneMode(group.CloneMode) {
					return OrderDraft{}, fmt.Errorf("modo de clonagem inválido")
				}
				if group.ImageSources != nil {
					return OrderDraft{}, fmt.Errorf("clonar formato não usa mapa de imagens fixo")
				}
			} else if group.VideoReferenceID != "" {
				return OrderDraft{}, fmt.Errorf("clonar formato exige um vídeo dos materiais deste produto; os demais formatos não usam vídeo de referência")
			}

			entry, ok := byFormat[group.Format]
			if !ok {
				return OrderDraft{}, fmt.Errorf("formato não encontrado nas instruções locais: %s. Atualize os formatos", group.Format)
			}
			if group.ImageSources != nil {
				if err := library.ValidateTakeImageSources(*group.ImageSources); err != nil {
					return OrderDraft{}, err
				}
				if *group.ImageSources != entry.ImageSources {
					return OrderDraft{}, fmt.Errorf("o mapa de imagens de %s mudou. Atualize os formatos", group.Format)
				}
			}
			if entry.MetadataPath != "" && group.Format != "clone" {
				copySources := entry.ImageSources
				group.ImageSources = &copySources
			}
			normalizedGroups = append(normalizedGroups, group)
		}
		product.Groups = normalizedGroups
		normalizedProducts = append(normalizedProducts, product)
	}
	if totalVariations > MaxVariationsPerOrder {
		return OrderDraft{}, fmt.Errorf("use produtos distintos e no máximo %d variações por pedido", MaxVariationsPerOrder)
	}
	draft.Products = normalizedProducts
	return draft, nil
}

func ContentHash(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	raw := strings.TrimSuffix(buf.String(), "\n")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:]), nil
}

func MarshalCompactJSON(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
