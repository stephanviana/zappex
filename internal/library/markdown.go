package library

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var formatIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
var QualifiedFormatIDPattern = regexp.MustCompile(`^(?:(?:official|personal)/)?[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// MarkdownCatalogue discovers formats without interpreting creative instructions.
func MarkdownCatalogue(files map[string]string) ([]CatalogueEntry, error) {
	if err := ValidateLibraryFiles(files); err != nil {
		return nil, err
	}
	entries := []CatalogueEntry{}
	for path, text := range files {
		if !strings.HasPrefix(path, "formatos/") || !strings.HasSuffix(path, ".md") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(path, "formatos/"), ".md")
		if !QualifiedFormatIDPattern.MatchString(id) {
			return nil, fmt.Errorf("identificador de formato inválido: %s", path)
		}
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("instruções vazias: %s", path)
		}
		name := id
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "# ") {
				if title := strings.TrimSpace(strings.TrimPrefix(line, "# ")); title != "" {
					name = title
				}
				break
			}
		}
		entries = append(entries, CatalogueEntry{Version: 2, ID: id, Name: name, Format: id, Label: name, Path: path})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	return entries, nil
}

// SelectedMarkdown retains the exact bytes required by a preparation.
func SelectedMarkdown(root string, selected []string) (map[string]string, error) {
	return (Store{Root: root}).SelectedMarkdown(selected)
}

func selectDocuments(files map[string]string, selected []string) (map[string]string, error) {
	result := map[string]string{}
	paths := []string{BaseDocument}
	for _, id := range selected {
		if !QualifiedFormatIDPattern.MatchString(id) {
			return nil, fmt.Errorf("formato inválido: %s", id)
		}
		paths = append(paths, "formatos/"+id+".md")
	}
	for _, path := range paths {
		if strings.TrimSpace(files[path]) == "" {
			return nil, fmt.Errorf("instruções ausentes ou vazias: %s", path)
		}
		result[path] = files[path]
	}
	return result, nil
}

// MarkdownStatus is read-only and never creates local metadata.
func MarkdownStatus(root string) (Status, error) {
	files, err := DraftFiles(root)
	if err != nil {
		return Status{}, err
	}
	return MarkdownState(files)
}

func MarkdownState(files map[string]string) (Status, error) {
	hash, err := FilesHash(files)
	if err != nil {
		return Status{}, err
	}
	status := Status{DraftHash: hash, Files: []string{}, Format: "markdown"}
	for path := range files {
		if strings.HasSuffix(path, ".md") {
			status.Files = append(status.Files, path)
		}
	}
	sort.Strings(status.Files)
	catalogue, problem := MarkdownCatalogue(files)
	status.Configured = len(catalogue) > 0 && strings.TrimSpace(files[BaseDocument]) != ""
	if problem != nil {
		message := problem.Error()
		status.Problem = &message
	}
	return status, nil
}

func ValidateMarkdown(files map[string]string) error {
	if strings.TrimSpace(files[BaseDocument]) == "" {
		return fmt.Errorf("instruções ausentes ou vazias: base.md")
	}
	entries, err := MarkdownCatalogue(files)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("adicione instruções em formatos/<id>.md")
	}
	return nil
}
