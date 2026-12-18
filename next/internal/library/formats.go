package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	formatIDPattern          = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
	formatPathPattern        = regexp.MustCompile(`^formatos/[a-z][a-z0-9-]*\.(md|json)$`)
	formatJSONPattern        = regexp.MustCompile(`^formatos/([a-z][a-z0-9-]*)\.json$`)
	formatMDPattern          = regexp.MustCompile(`^formatos/.*\.md$`)
	templateFilePattern      = regexp.MustCompile(`^(?:base\.md|formatos/[a-z][a-z0-9-]*\.md)$`)
	textFenceBlockPattern    = regexp.MustCompile("```text\\n([\\s\\S]*?)\\n```")
	crlfPattern              = regexp.MustCompile(`\r\n?`)
)

func ValidateTakeImageSources(s TakeImageSources) error {
	if s.Hook != "hook" {
		return fmt.Errorf("imagem de hook deve ser 'hook'")
	}
	if s.Body != "hook" && s.Body != "body" {
		return fmt.Errorf("imagem de body inválida")
	}
	if s.CTA != "hook" && s.CTA != "body" && s.CTA != "cta" {
		return fmt.Errorf("imagem de cta inválida")
	}
	if s.CTA == "body" && s.Body != "body" {
		return fmt.Errorf("CTA deve reutilizar o gerador original; Body reutilizado não pode ser origem")
	}
	return nil
}

func ValidateFormatDefinition(def FormatDefinition) error {
	if def.Version != 1 {
		return fmt.Errorf("version deve ser 1")
	}
	if len(def.ID) < 1 || len(def.ID) > 64 || !formatIDPattern.MatchString(def.ID) {
		return fmt.Errorf("ID de formato inválido")
	}
	name := strings.TrimSpace(def.Name)
	if len(name) < 1 || len([]rune(name)) > 100 {
		return fmt.Errorf("nome de formato inválido")
	}
	if err := ValidateTakeImageSources(def.Images); err != nil {
		return err
	}
	for _, ref := range []TemplateReference{def.Templates.Hook, def.Templates.Body, def.Templates.CTA} {
		if len(ref.File) > 180 || !templateFilePattern.MatchString(ref.File) {
			return fmt.Errorf("arquivo de template inválido: %s", ref.File)
		}
		heading := strings.TrimSpace(ref.Heading)
		if len(heading) < 1 || len([]rune(heading)) > 120 {
			return fmt.Errorf("título de template inválido")
		}
	}
	return nil
}

func parseStrictFormatDefinition(raw string) (FormatDefinition, error) {
	var def FormatDefinition
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&def); err != nil {
		return FormatDefinition{}, err
	}
	if err := ValidateFormatDefinition(def); err != nil {
		return FormatDefinition{}, err
	}
	return def, nil
}

func ReadNamedAnimation(markdown, heading string) (string, error) {
	normalized := crlfPattern.ReplaceAllString(markdown, "\n")
	parts := strings.Split("\n"+normalized, "\n## ")
	var matches []string
	for _, section := range parts[1:] {
		firstLine := strings.SplitN(section, "\n", 2)[0]
		title := strings.TrimSpace(strings.SplitN(firstLine, " — ", 2)[0])
		if title == heading {
			matches = append(matches, section)
		}
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("template ausente ou duplicado: %s", heading)
	}
	found := textFenceBlockPattern.FindStringSubmatch(matches[0])
	if len(found) < 2 {
		return "", fmt.Errorf("template de animação incompleto: %s", heading)
	}
	template := found[1]
	if !strings.Contains(template, "{{fala}}") {
		return "", fmt.Errorf("template de animação incompleto: %s", heading)
	}
	lines := strings.Split(strings.TrimSpace(template), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[len(lines)-1], "Visual exclusions:") {
		return "", fmt.Errorf("template de animação incompleto: %s", heading)
	}
	if hasUnsupportedTemplateToken(template) {
		return "", fmt.Errorf("template de animação incompleto: %s", heading)
	}
	return template, nil
}

func hasUnsupportedTemplateToken(template string) bool {
	rest := template
	for {
		idx := strings.Index(rest, "{{")
		if idx < 0 {
			return false
		}
		tail := rest[idx:]
		switch {
		case strings.HasPrefix(tail, "{{fala}}"):
			rest = tail[len("{{fala}}"):]
		case strings.HasPrefix(tail, "{{direcao}}"):
			rest = tail[len("{{direcao}}"):]
		case strings.HasPrefix(tail, "{{duracao_segundos}}"):
			rest = tail[len("{{duracao_segundos}}"):]
		default:
			return true
		}
	}
}

func LocalFormats(files map[string]string) ([]LocalFormat, error) {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	var unsupported []string
	for _, path := range paths {
		if strings.HasPrefix(path, "formatos/") && !formatPathPattern.MatchString(path) {
			unsupported = append(unsupported, path)
		}
	}
	if len(unsupported) > 0 {
		return nil, fmt.Errorf("arquivos de formato desconhecidos: %s", strings.Join(unsupported, ", "))
	}

	byID := map[string]LocalFormat{}
	var order []string
	for _, path := range paths {
		match := formatJSONPattern.FindStringSubmatch(path)
		if match == nil {
			continue
		}
		def, err := parseStrictFormatDefinition(files[path])
		if err != nil {
			return nil, fmt.Errorf("definição de formato inválida em %s: %v", path, err)
		}
		if def.ID != match[1] {
			return nil, fmt.Errorf("definição de formato inválida em %s: o ID deve ser igual ao nome do arquivo", path)
		}
		instructionPath := "formatos/" + def.ID + ".md"
		if strings.TrimSpace(files[instructionPath]) == "" {
			return nil, fmt.Errorf("definição de formato inválida em %s: faltam as instruções em %s", path, instructionPath)
		}
		byID[def.ID] = LocalFormat{
			Definition:   def,
			Path:         instructionPath,
			MetadataPath: path,
		}
		order = append(order, def.ID)
	}

	for _, id := range BuiltinFormatIDs {
		path := "formatos/" + id + ".md"
		if _, ok := byID[id]; !ok {
			if _, exists := files[path]; exists {
				def, _ := LegacyFormatDefinition(id)
				byID[id] = LocalFormat{Definition: def, Path: path}
				order = append(order, id)
			}
		}
	}

	if _, hasBase := files[BaseDocument]; !hasBase && len(byID) == 0 {
		for _, id := range BuiltinFormatIDs {
			def, _ := LegacyFormatDefinition(id)
			byID[id] = LocalFormat{Definition: def, Path: "instrucoes/" + id + ".md"}
			order = append(order, id)
		}
	}

	var missing []string
	for _, path := range paths {
		if !formatMDPattern.MatchString(path) {
			continue
		}
		matched := false
		for _, entry := range byID {
			if entry.Path == path {
				matched = true
				break
			}
		}
		if !matched {
			missing = append(missing, strings.TrimSuffix(path, ".md")+".json")
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("adicione as definições dos formatos em %s", strings.Join(missing, ", "))
	}

	result := make([]LocalFormat, 0, len(order))
	for _, id := range order {
		result = append(result, byID[id])
	}
	return result, nil
}

func ResolveLocalFormats(files map[string]string, selected []string) ([]ResolvedFormatDefinition, error) {
	entries, err := LocalFormats(files)
	if err != nil {
		return nil, err
	}
	selectedSet := map[string]bool{}
	for _, id := range selected {
		selectedSet[id] = true
	}
	var resolved []ResolvedFormatDefinition
	for _, entry := range entries {
		if entry.MetadataPath == "" {
			continue
		}
		if len(selected) > 0 && !selectedSet[entry.Definition.ID] {
			continue
		}
		templates := map[string]string{}
		for _, take := range []struct {
			key string
			ref TemplateReference
		}{
			{"hook", entry.Definition.Templates.Hook},
			{"body", entry.Definition.Templates.Body},
			{"cta", entry.Definition.Templates.CTA},
		} {
			text, ok := files[take.ref.File]
			if !ok || strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("template de %s/%s ausente: %s", entry.Definition.ID, take.key, take.ref.File)
			}
			tpl, err := ReadNamedAnimation(text, take.ref.Heading)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %v", entry.Definition.ID, take.key, err)
			}
			templates[take.key] = tpl
		}
		resolved = append(resolved, ResolvedFormatDefinition{
			Definition: entry.Definition,
			Templates:  templates,
		})
	}
	return resolved, nil
}

func Catalogue(files map[string]string) ([]CatalogueEntry, error) {
	if _, err := ResolveLocalFormats(files, nil); err != nil {
		return nil, err
	}
	entries, err := LocalFormats(files)
	if err != nil {
		return nil, err
	}
	catalogue := make([]CatalogueEntry, 0, len(entries))
	for _, entry := range entries {
		imageCount := distinctImageCount(entry.Definition.Images)
		var scenePlan *ScenePlanBounds
		if entry.Definition.ID == "clone" {
			imageCount = 3
			scenePlan = &ScenePlanBounds{MinImages: 1, MaxImages: 3}
		}
		catalogue = append(catalogue, CatalogueEntry{
			Version:      entry.Definition.Version,
			ID:           entry.Definition.ID,
			Name:         entry.Definition.Name,
			Templates:    entry.Definition.Templates,
			Format:       entry.Definition.ID,
			Label:        entry.Definition.Name,
			Path:         entry.Path,
			MetadataPath: entry.MetadataPath,
			ImageSources: entry.Definition.Images,
			Images:       imageCount,
			Videos:       3,
			ScenePlan:    scenePlan,
		})
	}
	return catalogue, nil
}

func distinctImageCount(s TakeImageSources) int {
	seen := map[string]bool{s.Hook: true, s.Body: true, s.CTA: true}
	return len(seen)
}

func marshalCompactJSON(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func marshalPrettyJSON(value any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
