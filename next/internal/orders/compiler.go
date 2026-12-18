package orders

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/materials"
	"flow-batch-automator/desktop/internal/security"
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

// MaterialFilename reproduces @flow-batch/protocol materialFilename (<id>.<ext>).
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
				label := library.BuiltinFormatLabels[group.Format]
				if label == "" {
					label = group.Format
				}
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

// CompileDispatchChunks validates a published preparation against local library rules
// and builds grouped DispatchCommand manifests (max 6 variations = 18 takes each).
func CompileDispatchChunks(
	order Summary,
	pub OrderPublication,
	rev library.Revision,
	clientID string,
	approvedAt int64,
) ([]batches.DispatchCommand, error) {
	plan, err := PlanVariations(order)
	if err != nil {
		return nil, err
	}
	if err := validatePublicationStructure(order, pub, plan); err != nil {
		return nil, err
	}
	resolvedFiles, err := library.ResolvedFiles(rev.Files)
	if err != nil {
		return nil, security.BadRequest(err.Error())
	}
	catalogue, err := library.Catalogue(resolvedFiles)
	if err != nil {
		return nil, security.BadRequest(err.Error())
	}
	catByID := make(map[string]library.CatalogueEntry, len(catalogue))
	for _, entry := range catalogue {
		catByID[entry.ID] = entry
	}
	matByID := make(map[string]materials.Material, len(order.Materials))
	for _, mat := range order.Materials {
		matByID[mat.ID] = mat
	}

	var allTakes []compiledTake
	for _, pProd := range pub.Products {
		prodSpec := findOrderProduct(order.ProductItems, pProd.ID)
		if prodSpec == nil {
			return nil, security.BadRequest("Produto não encontrado no pedido.")
		}
		refMat, ok := matByID[prodSpec.ReferenceID]
		if !ok || !refMat.Available {
			return nil, security.BadRequest("Foto principal do produto indisponível nos materiais.")
		}
		if err := validateProductPreserveCopy(prodSpec, pProd); err != nil {
			return nil, err
		}
		for _, pVar := range pProd.Variations {
			planned := findPlannedVariation(plan, pProd.ID, pVar.ID)
			if planned == nil {
				return nil, security.BadRequest("Variação publicada não pertence ao plano do pedido.")
			}
			takes, err := compileVariationTakes(order, *prodSpec, refMat, *planned, pVar, catByID, resolvedFiles)
			if err != nil {
				return nil, err
			}
			allTakes = append(allTakes, takes...)
		}
	}

	return chunkTakesIntoCommands(order, clientID, approvedAt, allTakes, matByID)
}

type compiledTake struct {
	variationID string
	refMaterial materials.Material
	importTake  batches.ImportTake
}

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
		if grp.Format != "clone" || grp.CloneMode != "preserve-copy" || grp.VideoReferenceID == "" {
			continue
		}
	}
	for _, pVar := range pProd.Variations {
		if pVar.Format != "clone" || pVar.CloneVideo == nil || pVar.CloneVideo.Mode != "preserve-copy" {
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

func compileVariationTakes(
	order Summary,
	prod OrderProduct,
	refMat materials.Material,
	planned VariationPlanItem,
	pVar PreparedVariation,
	catByID map[string]library.CatalogueEntry, files map[string]string,
) ([]compiledTake, error) {
	if pVar.Format != planned.Format {
		return nil, security.BadRequest("Formato publicado diverge do pedido.")
	}
	if pVar.CloneVideo != nil {
		expected := planned.CloneMode
		if expected == "" {
			expected = DefaultCloneMode
		}
		mode := pVar.CloneVideo.Mode
		if mode == "" {
			mode = DefaultCloneMode
		}
		if mode != expected || pVar.CloneVideo.MaterialID != planned.VideoReferenceID {
			return nil, security.BadRequest("O modo de clonagem ou o vídeo de referência diverge do pedido salvo.")
		}
	}
	if strings.TrimSpace(pVar.Copy.Hook) == "" || strings.TrimSpace(pVar.Copy.Body) == "" || strings.TrimSpace(pVar.Copy.CTA) == "" {
		return nil, security.BadRequest("Copy obrigatória em gancho, Body e CTA.")
	}

	hookID, err := batches.StableImportID([]string{"flow-take-v1", order.ID, planned.ID, "hook"})
	if err != nil {
		return nil, err
	}
	bodyID, err := batches.StableImportID([]string{"flow-take-v1", order.ID, planned.ID, "body"})
	if err != nil {
		return nil, err
	}
	ctaID, err := batches.StableImportID([]string{"flow-take-v1", order.ID, planned.ID, "cta"})
	if err != nil {
		return nil, err
	}

	stages, err := resolveVariationImagesAndDirs(planned, pVar, [3]string{hookID, bodyID, ctaID}, catByID)
	if err != nil {
		return nil, err
	}

	imgModel := order.EffectiveImageModel
	if imgModel == "" {
		imgModel = DefaultImageModel
	}
	vidModel := order.VideoModel
	if vidModel == "" {
		vidModel = LegacyOrderVideoModel
	}
	refPath := MaterialFilename(refMat)

	out := make([]compiledTake, 3)
	for i, st := range stages {
		imgPrompt, err := MarshalCompactJSON(st.image)
		if err != nil {
			return nil, err
		}
		if err := validatePrompt(imgPrompt); err != nil {
			return nil, err
		}
		vidPrompt, err := renderVideo(catByID[pVar.Format], files, i, st)
		if err != nil {
			return nil, err
		}
		out[i] = compiledTake{
			variationID: planned.ID,
			refMaterial: refMat,
			importTake: batches.ImportTake{
				ID:             st.takeID,
				Product:        clampText(prod.Name, 120),
				Video:          clampText(fmt.Sprintf("%s · %s", planned.Format, pVar.Name), 120),
				Take:           st.takeLabel,
				Reference:      refPath,
				ImageModel:     imgModel,
				VideoModel:     vidModel,
				Aspect:         "9:16",
				ReuseImageFrom: st.reuseFrom,
				Original: batches.OriginalPrompts{
					ImagePrompt: imgPrompt,
					VideoPrompt: vidPrompt,
					Copy:        st.copyText,
				},
				Output: &batches.TakeOutput{
					GroupID:  planned.ID,
					Filename: st.filename,
				},
			},
		}
	}
	return out, nil
}

type resolvedStage struct {
	takeID    string
	takeLabel string
	filename  string
	copyText  string
	direction string
	image     CreativeImage
	reuseFrom string
}

func resolveVariationImagesAndDirs(
	planned VariationPlanItem,
	pVar PreparedVariation,
	takeIDs [3]string,
	catByID map[string]library.CatalogueEntry,
) ([3]resolvedStage, error) {
	if pVar.Format == "clone" {
		return resolveCloneStages(planned, pVar, takeIDs)
	}
	if pVar.CloneVideo != nil {
		return [3]resolvedStage{}, security.BadRequest("Somente o formato clone aceita cloneVideo.")
	}
	entry, ok := catByID[pVar.Format]
	if !ok {
		return [3]resolvedStage{}, security.BadRequest("Formato ausente na biblioteca capturada: " + pVar.Format)
	}
	src := entry.ImageSources
	if pVar.ImageSources != nil && *pVar.ImageSources != src {
		return [3]resolvedStage{}, security.BadRequest("O mapa de imagens diverge do formato capturado.")
	}
	if pVar.HookImage == nil || strings.TrimSpace(pVar.HookImage.Prompt) == "" {
		return [3]resolvedStage{}, security.BadRequest("hookImage obrigatório no formato " + pVar.Format)
	}

	var bodyImg, ctaImg CreativeImage
	var bodyReuse, ctaReuse string
	switch src.Body {
	case "hook":
		if pVar.PresenterImage != nil {
			return [3]resolvedStage{}, security.BadRequest("Formato " + pVar.Format + " não deve enviar presenterImage.")
		}
		bodyImg = *pVar.HookImage
		bodyReuse = takeIDs[0]
	case "body":
		if pVar.PresenterImage == nil || strings.TrimSpace(pVar.PresenterImage.Prompt) == "" {
			return [3]resolvedStage{}, security.BadRequest("presenterImage obrigatório no formato " + pVar.Format)
		}
		bodyImg = *pVar.PresenterImage
	default:
		return [3]resolvedStage{}, security.BadRequest("Origem de imagem inválida para body.")
	}

	switch src.CTA {
	case "hook":
		if pVar.CTAImage != nil {
			return [3]resolvedStage{}, security.BadRequest("Formato " + pVar.Format + " não deve enviar ctaImage.")
		}
		ctaImg = *pVar.HookImage
		ctaReuse = takeIDs[0]
	case "body":
		if pVar.CTAImage != nil {
			return [3]resolvedStage{}, security.BadRequest("Formato " + pVar.Format + " reutiliza o Body no CTA e não usa ctaImage.")
		}
		ctaImg = bodyImg
		ctaReuse = takeIDs[1]
	case "cta":
		if pVar.CTAImage == nil || strings.TrimSpace(pVar.CTAImage.Prompt) == "" {
			return [3]resolvedStage{}, security.BadRequest("ctaImage obrigatório no formato " + pVar.Format)
		}
		ctaImg = *pVar.CTAImage
	default:
		return [3]resolvedStage{}, security.BadRequest("Origem de imagem inválida para cta.")
	}

	return [3]resolvedStage{
		{takeID: takeIDs[0], takeLabel: "gancho", filename: "01-Gancho.mp4", copyText: pVar.Copy.Hook, image: *pVar.HookImage},
		{takeID: takeIDs[1], takeLabel: "Body", filename: "02-Body.mp4", copyText: pVar.Copy.Body, image: bodyImg, reuseFrom: bodyReuse},
		{takeID: takeIDs[2], takeLabel: "CTA", filename: "03-CTA.mp4", copyText: pVar.Copy.CTA, image: ctaImg, reuseFrom: ctaReuse},
	}, nil
}

func resolveCloneStages(planned VariationPlanItem, pVar PreparedVariation, takeIDs [3]string) ([3]resolvedStage, error) {
	if pVar.CloneVideo != nil && pVar.CloneVideo.ScenePlan == nil {
		return legacyCloneStages(planned, pVar, takeIDs)
	}
	if pVar.HookImage != nil || pVar.PresenterImage != nil || pVar.CTAImage != nil || (pVar.CloneVideo != nil && pVar.CloneVideo.ImageStrategy != "") {
		return [3]resolvedStage{}, security.BadRequest("Clonagem com scenePlan não deve combinar hookImage, presenterImage ou ctaImage.")
	}
	cv := pVar.CloneVideo
	if cv == nil || cv.ScenePlan == nil {
		return [3]resolvedStage{}, security.BadRequest("Clonagem exige cloneVideo.scenePlan.")
	}
	if planned.VideoReferenceID != "" && cv.MaterialID != planned.VideoReferenceID {
		return [3]resolvedStage{}, security.BadRequest("cloneVideo.materialId difere do vídeo de referência do grupo.")
	}
	if strings.TrimSpace(cv.Analysis) == "" {
		return [3]resolvedStage{}, security.BadRequest("cloneVideo.analysis é obrigatório para justificar as cenas.")
	}
	scenesByID := make(map[string]CreativeImage, len(cv.ScenePlan.Scenes))
	for _, sc := range cv.ScenePlan.Scenes {
		if !sceneIDPattern.MatchString(sc.ID) || strings.TrimSpace(sc.Image.Prompt) == "" {
			return [3]resolvedStage{}, security.BadRequest("Cena inválida em cloneVideo.scenePlan.")
		}
		if _, dup := scenesByID[sc.ID]; dup {
			return [3]resolvedStage{}, security.BadRequest("ID de cena duplicado em cloneVideo.scenePlan.")
		}
		scenesByID[sc.ID] = sc.Image
	}
	if len(scenesByID) < 1 || len(scenesByID) > 3 {
		return [3]resolvedStage{}, security.BadRequest("scenePlan deve definir entre 1 e 3 cenas.")
	}

	stageSceneIDs := [3]string{cv.ScenePlan.Takes.Hook, cv.ScenePlan.Takes.Body, cv.ScenePlan.Takes.CTA}
	stageDirs := [3]string{cv.Directions.Hook, cv.Directions.Body, cv.Directions.CTA}
	stageCopies := [3]string{pVar.Copy.Hook, pVar.Copy.Body, pVar.Copy.CTA}
	labels := [3]string{"gancho", "Body", "CTA"}
	filenames := [3]string{"01-Gancho.mp4", "02-Body.mp4", "03-CTA.mp4"}

	firstGenerator := make(map[string]string)
	var stages [3]resolvedStage
	used := map[string]bool{}
	for i := 0; i < 3; i++ {
		used[stageSceneIDs[i]] = true
		img, ok := scenesByID[stageSceneIDs[i]]
		if !ok {
			return [3]resolvedStage{}, security.BadRequest("Cena associada ao take não existe em scenePlan.scenes.")
		}
		var reuse string
		if genTakeID, seen := firstGenerator[stageSceneIDs[i]]; seen {
			reuse = genTakeID
		} else {
			firstGenerator[stageSceneIDs[i]] = takeIDs[i]
		}
		stages[i] = resolvedStage{
			takeID:    takeIDs[i],
			takeLabel: labels[i],
			filename:  filenames[i],
			copyText:  stageCopies[i],
			direction: stageDirs[i],
			image:     img,
			reuseFrom: reuse,
		}
	}
	if len(used) != len(scenesByID) {
		return stages, security.BadRequest("Todas as cenas precisam estar associadas a um take.")
	}
	return stages, nil
}
