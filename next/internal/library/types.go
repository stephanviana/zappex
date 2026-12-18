package library

import "slices"

const (
	PreparationContract = "flow-orders/6"
	BaseDocument        = "base.md"
	LibraryDocument     = "biblioteca.md"
	MetadataFile        = "instrucoes.json"
	LegacyMetadataFile  = "biblioteca.json"
	BaseMarker          = "<!-- flow-base:1 -->"
	LibraryMarker       = "<!-- flow-biblioteca:1 -->"
)

var BuiltinFormatIDs = []string{
	"factory",
	"factory-group",
	"factory-truck",
	"factory-inclined",
	"factory-trio",
	"factory-cascade",
	"pov",
	"full-pov",
	"seller",
	"clone",
}

var BuiltinFormatLabels = map[string]string{
	"factory":          "Fábrica Padrão",
	"factory-group":    "Fábrica Grupo",
	"factory-truck":    "Fábrica + Caminhão",
	"factory-inclined": "Fábrica Esteira Inclinada",
	"factory-trio":     "Fábrica Trio + Esteira",
	"factory-cascade":  "Fábrica Cascata",
	"pov":              "POV + Vendedora",
	"full-pov":         "Full POV",
	"seller":           "Full Vendedora",
	"clone":            "Clonar formato de vídeo",
}

type TakeImageSources struct {
	Hook string `json:"hook"`
	Body string `json:"body"`
	CTA  string `json:"cta"`
}

type TemplateReference struct {
	File    string `json:"file"`
	Heading string `json:"heading"`
}

type FormatTemplates struct {
	Hook TemplateReference `json:"hook"`
	Body TemplateReference `json:"body"`
	CTA  TemplateReference `json:"cta"`
}

type FormatDefinition struct {
	Version   int              `json:"version"`
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Images    TakeImageSources `json:"images"`
	Templates FormatTemplates  `json:"templates"`
}

type ResolvedFormatDefinition struct {
	Definition FormatDefinition
	Templates  map[string]string
}

type LocalFormat struct {
	Definition   FormatDefinition
	Path         string
	MetadataPath string
}

type ScenePlanBounds struct {
	MinImages int `json:"minImages"`
	MaxImages int `json:"maxImages"`
}

type CatalogueEntry struct {
	Version      int              `json:"version"`
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Templates    FormatTemplates  `json:"templates"`
	Format       string           `json:"format"`
	Label        string           `json:"label"`
	Path         string           `json:"path"`
	MetadataPath string           `json:"metadataPath,omitempty"`
	ImageSources TakeImageSources `json:"imageSources"`
	Images       int              `json:"images"`
	Videos       int              `json:"videos"`
	ScenePlan    *ScenePlanBounds `json:"scenePlan,omitempty"`
}

type Status struct {
	LibraryID  string   `json:"libraryId"`
	Revision   *string  `json:"revision"`
	DraftHash  string   `json:"draftHash"`
	Changed    bool     `json:"changed"`
	Files      []string `json:"files"`
	Configured bool     `json:"configured"`
	Problem    *string  `json:"problem"`
	Format     string   `json:"format"`
}

type Revision struct {
	Revision  string            `json:"revision"`
	LibraryID string            `json:"libraryId"`
	CreatedAt int64             `json:"createdAt"`
	Message   string            `json:"message"`
	Files     map[string]string `json:"files"`
}

type Backup struct {
	Version   int               `json:"version"`
	LibraryID string            `json:"libraryId"`
	Current   *string           `json:"current"`
	Revisions []Revision        `json:"revisions"`
	Draft     map[string]string `json:"draft"`
}

type InstructionMetadata struct {
	Version   int     `json:"version"`
	LibraryID string  `json:"libraryId"`
	Current   *string `json:"current"`
}

func IsBuiltinFormat(id string) bool {
	return slices.Contains(BuiltinFormatIDs, id)
}

func LegacyFormatDefinition(id string) (FormatDefinition, bool) {
	if !IsBuiltinFormat(id) {
		return FormatDefinition{}, false
	}
	single := id == "full-pov" || id == "seller"
	heading := "Vendedora"
	switch {
	case id == "clone":
		heading = "Clonagem"
	case id == "factory-inclined":
		heading = "Esteira inclinada"
	case id == "factory-trio":
		heading = "Fábrica Trio"
	case id == "factory-cascade":
		heading = "Fábrica Cascata"
	case len(id) >= 7 && id[:7] == "factory":
		heading = "Fábrica"
	case id == "pov" || id == "full-pov":
		heading = "POV"
	}
	presenter := "Vendedora"
	if id == "clone" {
		presenter = "Clonagem"
	} else if id == "full-pov" {
		presenter = "POV"
	}
	bodyImg := "body"
	ctaImg := "body"
	if single {
		bodyImg = "hook"
		ctaImg = "hook"
	}
	return FormatDefinition{
		Version: 1,
		ID:      id,
		Name:    BuiltinFormatLabels[id],
		Images:  TakeImageSources{Hook: "hook", Body: bodyImg, CTA: ctaImg},
		Templates: FormatTemplates{
			Hook: TemplateReference{File: BaseDocument, Heading: heading},
			Body: TemplateReference{File: BaseDocument, Heading: presenter},
			CTA:  TemplateReference{File: BaseDocument, Heading: presenter},
		},
	}, true
}
