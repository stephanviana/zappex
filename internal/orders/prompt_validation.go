package orders

import (
	"strings"
	"unicode/utf16"
	"zappex/internal/security"
)

func validatePrompt(prompt string) error {
	if strings.TrimSpace(prompt) == "" || strings.Contains(prompt, "{{") || strings.Contains(prompt, "[INSERIR") {
		return security.BadRequest("Preencha o prompt completo sem campos pendentes.")
	}
	if len(utf16.Encode([]rune(prompt))) > 4096 {
		return security.BadRequest("O prompt excede 4096 caracteres. Reduza o texto antes de publicar.")
	}
	return nil
}
