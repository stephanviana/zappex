package orders

import (
	"strings"

	"flow-batch-automator/desktop/internal/batches"
	"flow-batch-automator/desktop/internal/security"
)

func historicalCommands(order Summary, p frozenPlan, client string, now int64) ([]batches.DispatchCommand, error) {
	p.References = nil
	for _, manifest := range p.Manifests {
		refs := []batches.ApprovedReference{}
		seen := map[string]bool{}
		for _, take := range manifest.Tasks {
			if seen[take.Reference] {
				continue
			}
			found := false
			for _, material := range order.Materials {
				if MaterialFilename(material) == take.Reference && material.Available {
					refs = append(refs, batches.ApprovedReference{Path: take.Reference, SHA256: material.SHA256, Size: material.Size})
					found = true
					break
				}
			}
			if !found {
				return nil, security.Conflict("Referência histórica indisponível. Preserve a preparação original.")
			}
			seen[take.Reference] = true
		}
		p.References = append(p.References, refs)
	}
	return p.commands(order, client, now)
}

func legacyCloneStages(planned VariationPlanItem, v PreparedVariation, ids [3]string) ([3]resolvedStage, error) {
	var empty [3]resolvedStage
	clone := v.CloneVideo
	if clone == nil || v.HookImage == nil || v.CTAImage != nil || strings.TrimSpace(clone.Analysis) == "" {
		return empty, security.BadRequest("Clonagem histórica exige análise e hookImage.")
	}
	if planned.VideoReferenceID != "" && clone.MaterialID != planned.VideoReferenceID {
		return empty, security.BadRequest("Vídeo de referência histórico divergente.")
	}
	shared := clone.ImageStrategy == "shared"
	if clone.ImageStrategy != "" && clone.ImageStrategy != "hook-body" && !shared {
		return empty, security.BadRequest("imageStrategy histórico inválido.")
	}
	if shared && v.PresenterImage != nil || !shared && v.PresenterImage == nil {
		return empty, security.BadRequest("As imagens não correspondem ao contrato histórico de clonagem.")
	}
	images := [3]CreativeImage{*v.HookImage, *v.HookImage, *v.HookImage}
	reuse := [3]string{"", ids[0], ids[0]}
	if !shared {
		images[1] = *v.PresenterImage
		images[2] = *v.PresenterImage
		reuse = [3]string{"", "", ids[1]}
	}
	copies := [3]string{v.Copy.Hook, v.Copy.Body, v.Copy.CTA}
	dirs := [3]string{clone.Directions.Hook, clone.Directions.Body, clone.Directions.CTA}
	labels := [3]string{"gancho", "Body", "CTA"}
	files := [3]string{"01-Gancho.mp4", "02-Body.mp4", "03-CTA.mp4"}
	for i := range empty {
		if strings.TrimSpace(images[i].Prompt) == "" {
			return empty, security.BadRequest("Prompt de imagem histórico vazio.")
		}
		empty[i] = resolvedStage{takeID: ids[i], takeLabel: labels[i], filename: files[i], copyText: copies[i], direction: dirs[i], image: images[i], reuseFrom: reuse[i]}
	}
	return empty, nil
}
