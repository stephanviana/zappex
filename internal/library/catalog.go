package library

import (
	"fmt"
	"strings"
)

// A Catalog is a single read of the package and the personal directory.
// Its hash and captures cover the effective text, never the installation paths.
type Catalog struct {
	Files   map[string]string
	Sources map[string]string
	Mode    string
}

func (s Store) Catalog() (Catalog, error) {
	local, err := DraftFiles(s.Root)
	if err != nil {
		return Catalog{}, err
	}
	if s.Namespaced {
		return s.qualifiedCatalog(local)
	}
	c := Catalog{Files: map[string]string{}, Sources: map[string]string{}}
	if s.Defaults != nil {
		defaults, err := s.Defaults()
		if err != nil {
			return Catalog{}, err
		}
		for path, text := range defaults {
			c.Files[path], c.Sources[path] = text, "official"
		}
	}
	for path, text := range local {
		// --library init creates an empty base, which carries no instructions.
		if path == BaseDocument && strings.TrimSpace(text) == "" && c.Files[path] != "" {
			continue
		}
		c.Files[path], c.Sources[path] = text, "personal"
	}
	if err := ValidateLibraryFiles(c.Files); err != nil {
		return Catalog{}, err
	}
	return c, nil
}

func (c Catalog) Entries() ([]CatalogueEntry, error) {
	entries, err := MarkdownCatalogue(c.Files)
	for i := range entries {
		entries[i].Source = c.Sources[entries[i].Path]
		if source, id, ok := strings.Cut(entries[i].ID, "/"); ok {
			if c.resolveLegacy(id) == entries[i].Path {
				entries[i].LegacyID = id
			}
			entries[i].Source = source
		}
	}
	return entries, err
}

func (c Catalog) Status() (Status, error) {
	status, err := MarkdownState(c.Files)
	status.Sources = c.Sources
	status.BaseMode = c.Mode
	return status, err
}

func (s Store) OrderFormats() ([]CatalogueEntry, error) {
	c, err := s.Catalog()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Files[BaseDocument]) == "" {
		return nil, fmt.Errorf("a biblioteca precisa de base.md com instruções")
	}
	return c.Entries()
}

func (s Store) SelectedMarkdown(selected []string) (map[string]string, error) {
	markdownEdits.Lock()
	defer markdownEdits.Unlock()
	c, err := s.Catalog()
	if err != nil {
		return nil, err
	}
	return c.Selected(selected)
}
