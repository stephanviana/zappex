package orders

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"flow-batch-automator/desktop/internal/library"
	"flow-batch-automator/desktop/internal/security"
)

func renderVideo(entry library.CatalogueEntry, files map[string]string, index int, stage resolvedStage) (string, error) {
	refs := entry.Templates
	ref := []library.TemplateReference{refs.Hook, refs.Body, refs.CTA}[index]
	template, err := library.ReadNamedAnimation(files[ref.File], ref.Heading)
	if err != nil {
		return "", security.BadRequest(fmt.Sprintf("%s • %s: %v", entry.Name, stage.takeLabel, err))
	}
	prompt := strings.NewReplacer("{{fala}}", stage.copyText, "{{direcao}}", stage.direction, "{{duracao_segundos}}", "8").Replace(template)
	if err := validatePrompt(prompt); err != nil {
		return "", err
	}
	return prompt, nil
}

func validatePrompt(prompt string) error {
	if strings.TrimSpace(prompt) == "" || strings.Contains(prompt, "{{") || strings.Contains(prompt, "[INSERIR") {
		return security.BadRequest("Preencha o prompt completo sem campos pendentes.")
	}
	if len(utf16.Encode([]rune(prompt))) > 4096 {
		return security.BadRequest("O prompt excede 4096 caracteres. Reduza o texto antes de publicar.")
	}
	return nil
}
