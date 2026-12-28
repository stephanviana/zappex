package orders

import (
	"reflect"
	"strings"

	"flashflow/internal/security"
)

// The old contract retains its original three-line transcript. New
// preparations bind the transcript to the ordered scene IDs.
func validatePreservedSpeech(mode string, product *OrderProduct, prepared PreparedProduct) error {
	if mode == AgentPreparation {
		return validateProductPreserveCopy(product, prepared)
	}
	byVideo := map[string][]SceneTranscript{}
	for _, v := range prepared.Variations {
		cv := v.CloneVideo
		if cv == nil || cv.Mode != "preserve-copy" {
			continue
		}
		transcript := cv.SceneTranscript
		// Accept an existing three-part transcript for the corresponding scene IDs.
		if len(transcript) == 0 && cv.Transcript != nil && len(v.Scenes) == 3 &&
			v.Scenes[0].ID == "hook" && v.Scenes[1].ID == "body" && v.Scenes[2].ID == "cta" {
			transcript = []SceneTranscript{{ID: "hook", Copy: cv.Transcript.Hook}, {ID: "body", Copy: cv.Transcript.Body}, {ID: "cta", Copy: cv.Transcript.CTA}}
		} else if cv.Transcript != nil {
			return security.BadRequest("Informe somente sceneTranscript para esta estrutura de cenas.")
		}
		if len(transcript) != len(v.Scenes) || len(transcript) == 0 || strings.TrimSpace(cv.Analysis) == "" {
			return security.BadRequest("preserve-copy exige a transcrição conferida de todas as cenas, inclusive cenas sem fala.")
		}
		for i, s := range v.Scenes {
			if transcript[i].ID != s.ID || transcript[i].Copy != s.Copy {
				return security.BadRequest("Cada fala deve coincidir literalmente com a cena da transcrição.")
			}
		}
		if previous, exists := byVideo[cv.MaterialID]; exists && !reflect.DeepEqual(previous, transcript) {
			return security.BadRequest("A transcrição deve ser idêntica entre variações do mesmo MP4.")
		}
		byVideo[cv.MaterialID] = transcript
	}
	return nil
}
