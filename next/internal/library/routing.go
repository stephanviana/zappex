package library

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type sectionLayout struct {
	filename string
	marker   string
	labels   map[string]string
	order    []string
}

var baseLayout = sectionLayout{
	filename: BaseDocument,
	marker:   BaseMarker,
	labels: map[string]string{
		"common":    "Regras gerais",
		"copy":      "Copy",
		"image":     "Imagem",
		"animation": "Templates de animação",
	},
	order: []string{"common", "copy", "image", "animation"},
}

func legacyLayout() sectionLayout {
	labels := map[string]string{
		"common":    "Regras gerais",
		"copy":      "Copy",
		"image":     "Imagem",
		"animation": "Templates de animação",
	}
	order := []string{"common", "copy", "image"}
	for _, format := range BuiltinFormatIDs {
		labels[format] = "Formato " + format
		order = append(order, format)
	}
	order = append(order, "animation")
	return sectionLayout{
		filename: LibraryDocument,
		marker:   LibraryMarker,
		labels:   labels,
		order:    order,
	}
}

var (
	fencePattern   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	headingPattern = regexp.MustCompile(`^# \[([^\]]+)\](?:\s.*)?$`)
)

func IsModular(files map[string]string) bool {
	if _, ok := files[BaseDocument]; ok {
		return true
	}
	for path := range files {
		if strings.HasPrefix(path, "formatos/") {
			return true
		}
	}
	return false
}

func DocumentText(sections map[string]string, layout sectionLayout) string {
	var b strings.Builder
	b.WriteString(layout.marker)
	b.WriteString("\n\n")
	for index, key := range layout.order {
		if index > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("# [")
		b.WriteString(key)
		b.WriteString("] ")
		b.WriteString(layout.labels[key])
		b.WriteString("\n\n")
		b.WriteString(sections[key])
	}
	b.WriteString("\n")
	return b.String()
}

func DocumentSections(text string, layout sectionLayout) (map[string]string, error) {
	text = strings.TrimPrefix(text, "\uFEFF")
	text = crlfPattern.ReplaceAllString(text, "\n")
	if !strings.HasPrefix(text, layout.marker+"\n") {
		return nil, fmt.Errorf("%s exige o marcador %s", layout.filename, layout.marker)
	}
	sections := map[string]string{}
	active := ""
	fence := ""
	var body []string
	finish := func() {
		if active != "" {
			joined := strings.Join(body, "\n")
			joined = trimBlankEdges(joined)
			sections[active] = joined
		}
	}
	rest := text[len(layout.marker)+1:]
	for _, line := range strings.Split(rest, "\n") {
		if m := fencePattern.FindStringSubmatch(line); m != nil {
			if fence == "" {
				fence = m[1]
			} else if m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(m[2]) == "" {
				fence = ""
			}
		}
		if fence == "" {
			if m := headingPattern.FindStringSubmatch(line); m != nil {
				finish()
				key := m[1]
				if _, valid := layout.labels[key]; !valid {
					return nil, fmt.Errorf("seção inválida ou repetida em %s: %s", layout.filename, key)
				}
				if _, exists := sections[key]; exists || key == active {
					return nil, fmt.Errorf("seção inválida ou repetida em %s: %s", layout.filename, key)
				}
				active = key
				body = nil
				continue
			}
		}
		if active != "" {
			body = append(body, line)
		} else if strings.TrimSpace(line) != "" {
			return nil, fmt.Errorf("coloque as instruções dentro das seções de %s", layout.filename)
		}
	}
	if fence != "" {
		return nil, fmt.Errorf("feche o bloco de código em %s", layout.filename)
	}
	finish()
	return sections, nil
}

func trimBlankEdges(text string) string {
	lines := strings.Split(text, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return strings.Join(lines[start:end], "\n")
}

func BaseSections(text string) (map[string]string, error) {
	return DocumentSections(text, baseLayout)
}

func BaseDocumentText(sections map[string]string) string {
	return DocumentText(sections, baseLayout)
}

func EmptyModules() map[string]string {
	files := map[string]string{
		BaseDocument: BaseDocumentText(map[string]string{}),
	}
	for _, id := range BuiltinFormatIDs {
		files["formatos/"+id+".md"] = ""
	}
	return files
}

func ValidateModules(files map[string]string) error {
	var unexpected []string
	for path := range files {
		if path != BaseDocument && !formatPathPattern.MatchString(path) {
			unexpected = append(unexpected, path)
		}
	}
	if len(unexpected) > 0 {
		return fmt.Errorf("não misture layouts ou arquivos desconhecidos na biblioteca modular: %s", strings.Join(unexpected, ", "))
	}
	base, ok := files[BaseDocument]
	if !ok {
		return fmt.Errorf("biblioteca modular incompleta: falta base.md")
	}
	if _, err := BaseSections(base); err != nil {
		return err
	}
	_, err := LocalFormats(files)
	return err
}

func ResolvedFiles(files map[string]string) (map[string]string, error) {
	if IsModular(files) {
		if err := ValidateModules(files); err != nil {
			return nil, err
		}
		return files, nil
	}
	doc, hasDoc := files[LibraryDocument]
	if !hasDoc {
		return files, nil
	}
	if len(files) != 1 {
		return nil, fmt.Errorf("use biblioteca.md ou os arquivos separados; converta a biblioteca antes de misturar os formatos")
	}
	sections, err := DocumentSections(doc, legacyLayout())
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for key, content := range sections {
		if strings.TrimSpace(content) != "" {
			out["instrucoes/"+key+".md"] = content
		}
	}
	var common []string
	for _, key := range []string{"common", "copy", "image"} {
		if strings.TrimSpace(sections[key]) != "" {
			common = append(common, "instrucoes/"+key+".md")
		}
	}
	formats := map[string][]string{}
	for _, format := range BuiltinFormatIDs {
		if strings.TrimSpace(sections[format]) != "" {
			formats[format] = []string{"instrucoes/" + format + ".md"}
		} else {
			formats[format] = []string{}
		}
	}
	routingJSON, err := marshalCompactJSON(routingConfig{
		Version:   2,
		Animation: "instrucoes/animation.md",
		Common:    common,
		Formats:   formats,
	})
	if err != nil {
		return nil, err
	}
	out["instrucoes/rotas.json"] = routingJSON
	return out, nil
}

type routingConfig struct {
	Version   int                 `json:"version,omitempty"`
	Animation string              `json:"animation"`
	Common    []string            `json:"common"`
	Formats   map[string][]string `json:"formats"`
}

func modularRouting(files map[string]string) (routingConfig, error) {
	if err := ValidateModules(files); err != nil {
		return routingConfig{}, err
	}
	sections, err := BaseSections(files[BaseDocument])
	if err != nil {
		return routingConfig{}, err
	}
	var common []string
	for _, key := range []string{"common", "copy", "image"} {
		if strings.TrimSpace(sections[key]) != "" {
			common = []string{BaseDocument}
			break
		}
	}
	entries, err := LocalFormats(files)
	if err != nil {
		return routingConfig{}, err
	}
	formats := map[string][]string{}
	for _, entry := range entries {
		if strings.TrimSpace(files[entry.Path]) == "" {
			formats[entry.Definition.ID] = []string{}
			continue
		}
		seen := map[string]bool{entry.Path: true}
		paths := []string{entry.Path}
		if entry.MetadataPath != "" {
			candidates := []string{
				entry.MetadataPath,
				entry.Definition.Templates.Hook.File,
				entry.Definition.Templates.Body.File,
				entry.Definition.Templates.CTA.File,
			}
			for _, candidate := range candidates {
				if !seen[candidate] {
					if _, exists := files[candidate]; exists {
						seen[candidate] = true
						paths = append(paths, candidate)
					}
				}
			}
		}
		formats[entry.Definition.ID] = paths
	}
	return routingConfig{
		Version:   2,
		Animation: BaseDocument,
		Common:    common,
		Formats:   formats,
	}, nil
}

func routingForFiles(files map[string]string) (routingConfig, error) {
	if IsModular(files) {
		return modularRouting(files)
	}
	resolved, err := ResolvedFiles(files)
	if err != nil {
		return routingConfig{}, err
	}
	raw, ok := resolved["instrucoes/rotas.json"]
	if !ok || raw == "" {
		return routingConfig{}, fmt.Errorf("pacote de instruções incompleto: falta instrucoes/rotas.json")
	}
	var cfg routingConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return routingConfig{}, fmt.Errorf("instrucoes/rotas.json contém JSON inválido")
	}
	if cfg.Animation == "" {
		cfg.Animation = "instrucoes/animacao.md"
	}
	return cfg, nil
}

func ValidateLibrary(files map[string]string, formats []string) error {
	if len(formats) == 0 {
		entries, err := LocalFormats(files)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			formats = append(formats, entry.Definition.ID)
		}
	}
	modular := IsModular(files)
	_, hasDoc := files[LibraryDocument]
	resolved, err := ResolvedFiles(files)
	if err != nil {
		return err
	}
	cfg, err := routingForFiles(files)
	if err != nil {
		return err
	}
	var missingBases []string
	for _, format := range formats {
		if len(cfg.Formats[format]) == 0 {
			missingBases = append(missingBases, format)
		}
	}
	if len(cfg.Common) == 0 || len(missingBases) > 0 {
		switch {
		case modular:
			return fmt.Errorf("biblioteca modular incompleta: preencha [common], [copy] ou [image] em base.md e os formatos solicitados")
		case hasDoc:
			return fmt.Errorf("pacote de instruções incompleto: preencha as regras gerais, copy ou imagem e as seções dos formatos em biblioteca.md")
		default:
			return fmt.Errorf("pacote de instruções incompleto: configure as regras comuns e as bases em instrucoes/rotas.json")
		}
	}
	selected := map[string]bool{}
	for _, path := range cfg.Common {
		selected[path] = true
	}
	for _, format := range formats {
		for _, path := range cfg.Formats[format] {
			selected[path] = true
		}
	}
	for path := range selected {
		if strings.TrimSpace(resolved[path]) == "" {
			return fmt.Errorf("instruções ausentes ou vazias: %s", path)
		}
	}
	if _, err := ResolveLocalFormats(files, formats); err != nil {
		return err
	}
	entries, err := LocalFormats(files)
	if err != nil {
		return err
	}
	allDefined := true
	for _, format := range formats {
		found := false
		for _, entry := range entries {
			if entry.Definition.ID == format && entry.MetadataPath != "" {
				found = true
				break
			}
		}
		if !found {
			allDefined = false
			break
		}
	}
	if allDefined {
		return nil
	}
	animation := ""
	if modular {
		sections, err := BaseSections(files[BaseDocument])
		if err != nil {
			return err
		}
		animation = sections["animation"]
		if strings.TrimSpace(animation) == "" {
			return fmt.Errorf("biblioteca incompleta: preencha [animation] em base.md")
		}
	} else {
		rawAnim, ok := resolved[cfg.Animation]
		if !ok || strings.TrimSpace(rawAnim) == "" {
			return fmt.Errorf("pacote de instruções incompleto: falta %s", cfg.Animation)
		}
		animation = crlfPattern.ReplaceAllString(strings.TrimPrefix(rawAnim, "\uFEFF"), "\n")
	}
	return validateLegacyAnimationTemplates(animation, cfg.Version == 2, strings.TrimSpace(files["formatos/factory-trio.md"]) != "", containsString(formats, "factory-cascade"))
}

func validateLegacyAnimationTemplates(markdown string, requireInclined, requireTrio, requireCascade bool) error {
	for _, spec := range []struct {
		heading  string
		name     string
		required bool
	}{
		{"Fábrica", "factory", true},
		{"Esteira inclinada", "factory-inclined", requireInclined},
		{"Fábrica Trio", "factory-trio", requireTrio},
		{"Fábrica Cascata", "factory-cascade", requireCascade},
		{"Vendedora", "seller", true},
		{"POV", "pov", true},
		{"Clonagem", "clone", true},
	} {
		idx := strings.Index(markdown, "## "+spec.heading+" — ")
		if idx < 0 {
			if !spec.required {
				continue
			}
			return fmt.Errorf("template de animação incompleto: %s", spec.heading)
		}
		section := markdown[idx:]
		if next := strings.Index(section, "\n## "); next >= 0 {
			section = section[:next]
		}
		found := textFenceBlockPattern.FindStringSubmatch(section)
		if len(found) < 2 || !strings.Contains(found[1], "{{fala}}") {
			return fmt.Errorf("template de animação incompleto: %s", spec.heading)
		}
		lines := strings.Split(strings.TrimSpace(found[1]), "\n")
		if len(lines) == 0 || !strings.HasPrefix(lines[len(lines)-1], "Visual exclusions:") {
			return fmt.Errorf("template de animação incompleto: %s", spec.heading)
		}
	}
	return nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
