package library

import (
	"fmt"
	"strings"
)

const OfficialBase = "instrucoes/base-oficial.md"
const PersonalBase = "instrucoes/base-pessoal.md"

func (s Store) qualifiedCatalog(local map[string]string) (Catalog, error) {
	c := Catalog{Files: map[string]string{}, Sources: map[string]string{}}
	official := map[string]string{}
	if s.Defaults != nil {
		var err error
		official, err = s.Defaults()
		if err != nil {
			return Catalog{}, err
		}
	}
	for source, files := range map[string]map[string]string{"official": official, "personal": local} {
		if err := ValidateLibraryFiles(files); err != nil {
			return Catalog{}, err
		}
		for path, text := range files {
			target := path
			switch {
			case path == BaseDocument:
				if source == "official" {
					target = OfficialBase
				} else {
					target = PersonalBase
				}
			case strings.HasPrefix(path, "formatos/"):
				target = "formatos/" + source + "/" + strings.TrimPrefix(path, "formatos/")
			default:
				if source == "official" {
					continue
				}
				if strings.HasPrefix(path, "instrucoes/") {
					target = "instrucoes/personal/" + strings.TrimPrefix(path, "instrucoes/")
				}
			}
			c.Files[target], c.Sources[target] = text, source
		}
	}
	mode := ""
	if s.BaseMode != nil {
		var err error
		mode, err = s.BaseMode()
		if err != nil {
			return Catalog{}, err
		}
	}
	if mode == "" {
		mode = "official"
		if strings.TrimSpace(local[BaseDocument]) != "" {
			mode = "personal"
		}
	}
	c.Mode = mode
	c.Files["instrucoes/modo-base.json"] = `{"mode":"` + mode + `"}`
	switch mode {
	case "official":
		c.Files[BaseDocument] = official[BaseDocument]
	case "personal":
		c.Files[BaseDocument] = local[BaseDocument]
	case "complementary":
		if strings.TrimSpace(official[BaseDocument]) != "" && strings.TrimSpace(local[BaseDocument]) != "" {
			c.Files[BaseDocument] = "# Regras gerais oficiais\n\n" + official[BaseDocument] + "\n\n# Instruções complementares do usuário\n\nEm conflitos criativos, estas instruções complementares prevalecem sobre as regras gerais oficiais.\n\n" + local[BaseDocument]
		}
	default:
		return Catalog{}, fmt.Errorf("modo de regras gerais inválido")
	}
	c.Sources[BaseDocument] = mode
	return c, nil
}

func (c Catalog) resolveLegacy(id string) string {
	path := "formatos/" + id + ".md"
	if _, ok := c.Files[path]; ok {
		return path
	}
	for _, source := range []string{"personal", "official"} {
		qualified := "formatos/" + source + "/" + id + ".md"
		if _, ok := c.Files[qualified]; ok {
			return qualified
		}
	}
	return path
}

func (c Catalog) FormatPath(id string) (string, error) {
	if !QualifiedFormatIDPattern.MatchString(id) {
		return "", fmt.Errorf("formato inválido: %s", id)
	}
	path := "formatos/" + id + ".md"
	if !strings.Contains(id, "/") {
		path = c.resolveLegacy(id)
	}
	if strings.TrimSpace(c.Files[path]) == "" {
		return "", fmt.Errorf("instruções ausentes ou vazias: %s", path)
	}
	return path, nil
}

func (c Catalog) Selected(ids []string) (map[string]string, error) {
	if strings.TrimSpace(c.Files[BaseDocument]) == "" {
		return nil, fmt.Errorf("instruções ausentes ou vazias: base.md (%s)", c.Mode)
	}
	result := map[string]string{BaseDocument: c.Files[BaseDocument]}
	for _, id := range ids {
		path, err := c.FormatPath(id)
		if err != nil {
			return nil, err
		}
		// Retain legacy capture paths and identifiers for existing unqualified orders.
		result["formatos/"+id+".md"] = c.Files[path]
	}
	return result, nil
}

func IsCloneFormat(id string) bool {
	return id == "clone" || id == "official/clone" || id == "personal/clone"
}
