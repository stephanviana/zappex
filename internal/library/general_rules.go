package library

import (
	"fmt"
	"path/filepath"
	"strings"
)

type GeneralRules struct {
	Official string `json:"official"`
	Personal string `json:"personal"`
	Mode     string `json:"mode"`
	Text     string `json:"text"`
	Hash     string `json:"hash"`
}

func (s Store) GeneralRules() (GeneralRules, error) {
	catalog, err := s.Catalog()
	if err != nil {
		return GeneralRules{}, err
	}
	hash, err := FilesHash(catalog.Files)
	return GeneralRules{Official: catalog.Files[OfficialBase], Personal: catalog.Files[PersonalBase], Mode: catalog.Mode, Text: catalog.Files[BaseDocument], Hash: hash}, err
}

func (s Store) SaveGeneralRules(mode, text, expected string) (GeneralRules, error) {
	markdownEdits.Lock()
	defer markdownEdits.Unlock()
	if s.SetBaseMode == nil {
		return GeneralRules{}, fmt.Errorf("configuração de regras gerais indisponível")
	}
	current, err := s.GeneralRules()
	if err != nil {
		return GeneralRules{}, err
	}
	if current.Hash != expected {
		return GeneralRules{}, fmt.Errorf("a biblioteca mudou; leia o contexto antes de editar")
	}
	if mode != "official" && mode != "complementary" && mode != "personal" {
		return GeneralRules{}, fmt.Errorf("modo de regras gerais inválido")
	}
	if mode != "personal" && strings.TrimSpace(current.Official) == "" {
		return GeneralRules{}, fmt.Errorf("instale as regras oficiais para utilizar este modo")
	}
	if mode != "official" && strings.TrimSpace(text) == "" {
		return GeneralRules{}, fmt.Errorf("preencha as instruções pessoais para utilizar este modo")
	}
	if err = ValidateLibraryFiles(map[string]string{BaseDocument: text}); err != nil {
		return GeneralRules{}, err
	}
	if text != current.Personal {
		if err = EnsureDirectory(s.Root); err != nil {
			return GeneralRules{}, err
		}
		if err = AtomicWrite(filepath.Join(s.Root, BaseDocument), text); err != nil {
			return GeneralRules{}, err
		}
	}
	if err = s.SetBaseMode(mode); err != nil {
		return GeneralRules{}, fmt.Errorf("as instruções pessoais foram salvas, mas o modo não foi atualizado: %w", err)
	}
	return s.GeneralRules()
}
