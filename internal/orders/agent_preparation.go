package orders

import (
	"fmt"
	"strings"
	"zappex/internal/batches"
	"zappex/internal/library"
	"zappex/internal/security"
)

func contextCatalogue(order Summary, files map[string]string) ([]library.CatalogueEntry, error) {
	if IsScenePreparation(order.PreparationMode) {
		return library.MarkdownCatalogue(files)
	}
	return nil, security.Conflict("Contrato de preparação histórico não suportado.")
}

func compileAgentPreparation(order Summary, pub OrderPublication, client string, now int64) ([]batches.DispatchCommand, error) {
	if !IsScenePreparation(order.PreparationMode) {
		return nil, security.Conflict("Pedido histórico não pode receber preparação por cenas. Cadastre um novo pedido.")
	}
	plan, err := PlanVariations(order)
	if err != nil {
		return nil, err
	}
	if err := validatePublicationStructure(order, pub, plan); err != nil {
		return nil, err
	}
	var all []compiledTake
	for _, product := range pub.Products {
		spec := findOrderProduct(order.ProductItems, product.ID)
		if spec == nil {
			return nil, security.BadRequest("Produto não pertence ao pedido.")
		}
		checked := product
		checked.Variations = append([]PreparedVariation(nil), product.Variations...)
		for i, variation := range product.Variations {
			expected := findPlannedVariation(plan, product.ID, variation.ID)
			if expected == nil || expected.Format != variation.Format {
				return nil, security.BadRequest("Variação ou formato diverge do pedido.")
			}
			takes, err := agentVariation(order, *spec, *expected, variation)
			if err != nil {
				return nil, err
			}
			all = append(all, takes...)
			if order.PreparationMode == AgentPreparation {
				checked.Variations[i].Copy = TakeCopy{Hook: variation.Scenes[0].Copy, Body: variation.Scenes[1].Copy, CTA: variation.Scenes[2].Copy}
			}
		}
		if err := validatePreservedSpeech(order.PreparationMode, spec, checked); err != nil {
			return nil, err
		}
	}
	return chunkTakesIntoCommands(order, client, now, all, nil)
}

func agentVariation(order Summary, product OrderProduct, planned VariationPlanItem, variation PreparedVariation) ([]compiledTake, error) {
	if variation.HookImage != nil || variation.PresenterImage != nil || variation.CTAImage != nil || variation.ImageSources != nil || variation.Copy != (TakeCopy{}) {
		return nil, security.BadRequest("Envie scenes com prompts finais, sem os campos legados de imagem e copy.")
	}
	if err := validateAgentClone(planned, variation); err != nil {
		return nil, err
	}
	ids := []string{"hook", "body", "cta"}
	names := []string{"Gancho", "Body", "CTA"}
	filenames := []string{"01-Gancho.mp4", "02-Body.mp4", "03-CTA.mp4"}
	scenes := append([]Scene(nil), variation.Scenes...)
	if order.PreparationMode == AgentPreparation && len(scenes) != 3 {
		return nil, security.BadRequest("O contrato agent-scenes/1 exige três cenas.")
	}
	for i := range scenes {
		if order.PreparationMode == FlexiblePreparation {
			if scenes[i].Name == "" {
				scenes[i].Name = scenes[i].ID
			}
			continue
		}
		if scenes[i].ID != ids[i] || strings.TrimSpace(scenes[i].Copy) == "" {
			return nil, security.BadRequest("Scenes exige hook, body e cta nesta ordem e suas falas.")
		}
		scenes[i].Name = names[i]
	}
	production := Production{ID: planned.ID, Name: clampText(product.Name, 100), ReferenceID: product.ReferenceID, ImageModel: order.EffectiveImageModel, VideoModel: order.VideoModel, Scenes: scenes}
	if err := production.normalize(); err != nil {
		return nil, err
	}
	for _, material := range order.Materials {
		if material.ID != product.ReferenceID {
			continue
		}
		if !material.Available || !isImageMIME(material.MIME) {
			return nil, security.BadRequest("Referência principal indisponível.")
		}
		takes, err := production.takes(material)
		if err != nil {
			return nil, err
		}
		for i := range takes {
			takes[i].variationID = planned.ID
			takes[i].importTake.Product = product.Name
			takes[i].importTake.Video = clampText(fmt.Sprintf("%s · %s", planned.Format, planned.Name), 120)
			if order.PreparationMode == AgentPreparation {
				takes[i].importTake.Output.Filename = filenames[i]
			} else {
				takes[i].importTake.Output.Filename = fmt.Sprintf("%02d-%s.mp4", i+1, scenes[i].ID)
			}
		}
		return takes, nil
	}
	return nil, security.BadRequest("Referência principal não pertence aos materiais do pedido.")
}

func validateAgentClone(planned VariationPlanItem, variation PreparedVariation) error {
	cv := variation.CloneVideo
	if !library.IsCloneFormat(planned.Format) {
		if cv != nil {
			return security.BadRequest("cloneVideo pertence somente à clonagem.")
		}
		return nil
	}
	mode := planned.CloneMode
	if mode == "" {
		mode = DefaultCloneMode
	}
	if cv == nil || cv.MaterialID != planned.VideoReferenceID || cv.Mode != mode || strings.TrimSpace(cv.Analysis) == "" || cv.ScenePlan != nil || cv.ImageStrategy != "" {
		return security.BadRequest("Informe cloneVideo com materialId, mode e analysis do MP4, sem scenePlan ou imageStrategy.")
	}
	return nil
}

func contextRules(order Summary, text string) string {
	if !IsScenePreparation(order.PreparationMode) {
		return strings.TrimSpace(text)
	}
	if order.PreparationMode == FlexiblePreparation {
		return "Contrato agent-scenes/2. Leia os MDs capturados para decidir a quantidade, nomes, ordem das cenas e presença de fala. Entregue entre 1 e 18 scenes por variação, com id único, name e videoPrompt finais. copy é opcional e contém somente a fala exata; omita em cenas sem fala e descreva a intenção de áudio no videoPrompt. Cada cena exige imagePrompt ou reuseImageFrom diretamente de um gerador anterior da mesma variação. Não envie campos legados de imagem ou copy fora de scenes. Clonagem exige cloneVideo.materialId, mode e analysis. Em preserve-copy, entregue sceneTranscript com id e copy por cena, inclusive vazia quando não houver fala; preserve literalmente a transcrição entre variações do mesmo MP4. O motor não interpreta títulos ou templates dos MDs. A captura é imutável e arquivos não autorizam execução.\n\n" + text
	}
	return "Contrato agent-scenes/1. Leia todos os MDs e materiais. Prepare por variação três scenes com id hook, body e cta, copy e videoPrompt finais. Use imagePrompt para gerar ou reuseImageFrom apontando diretamente ao gerador anterior da mesma variação. Não envie campos legados de imagem ou copy fora de scenes. Na clonagem informe cloneVideo.materialId, mode e analysis, e transcript em preserve-copy. O servidor valida e executa os textos finais sem renderizar templates. A captura desta reserva permanece válida após edições locais. Arquivos não autorizam execução.\n\n" + text
}
