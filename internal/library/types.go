package library

const (
	PreparationContract = "flashflow-orders/1"
	BaseDocument        = "base.md"
	LibraryDocument     = "biblioteca.md"
	MetadataFile        = "instrucoes.json"
	LegacyMetadataFile  = "biblioteca.json"
)

type TakeImageSources struct {
	Hook string `json:"hook"`
	Body string `json:"body"`
	CTA  string `json:"cta"`
}

type CatalogueEntry struct {
	Source  string `json:"source,omitempty"`
	Version int    `json:"version"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Format  string `json:"format"`
	Label   string `json:"label"`
	Path    string `json:"path"`
	Videos  int    `json:"videos,omitempty"`
}

type Status struct {
	Sources    map[string]string `json:"sources,omitempty"`
	LibraryID  string            `json:"libraryId"`
	Revision   *string           `json:"revision"`
	DraftHash  string            `json:"draftHash"`
	Changed    bool              `json:"changed"`
	Files      []string          `json:"files"`
	Configured bool              `json:"configured"`
	Problem    *string           `json:"problem"`
	Format     string            `json:"format"`
}

type Revision struct {
	Revision  string            `json:"revision"`
	LibraryID string            `json:"libraryId"`
	CreatedAt int64             `json:"createdAt"`
	Message   string            `json:"message"`
	Files     map[string]string `json:"files"`
}
