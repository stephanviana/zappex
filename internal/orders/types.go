package orders

import (
	"flashflow/internal/library"
	"flashflow/internal/materials"
)

const (
	OrderGroupLimit        = 64
	MaxProductsPerOrder    = 30
	MaxMaterialsPerProduct = 30
	MaxVariationsPerOrder  = 120
	MaxVariationsPerGroup  = 20
	DefaultImageModel      = "BELUGA_THINKING_MED"
	DefaultOrderVideoModel = "veo_3_1_i2v_lite"
	LegacyOrderVideoModel  = "abra_i2v_8s"
	DefaultCloneMode       = "adapt-format"
)

type ModelOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

var ImageModels = []ModelOption{
	{ID: "BELUGA_THINKING_MED", Label: "Nano Banana 3"},
	{ID: "BELUGA", Label: "Nano Banana 2.1"},
	{ID: "HARBOR_SEAL", Label: "Nano Banana 2 Lite"},
	{ID: "GEM_PIX_2", Label: "Nano Banana Pro"},
}

var VideoModels = []ModelOption{
	{ID: "veo_3_1_i2v_lite", Label: "Veo 3.1 Lite"},
	{ID: "veo_3_1_i2v_s_fast_portrait_ultra", Label: "Veo 3.1 Fast"},
	{ID: "veo_3_1_i2v_s_portrait", Label: "Veo 3.1 Quality"},
	{ID: "abra_i2v_8s", Label: "Omni 1.1 Flash"},
	{ID: "macaron_cookie_i2v_8s", Label: "Omni 1.2 Flash"},
}

var CloneModes = []ModelOption{
	{ID: "adapt-format", Label: "Adaptar formato e criar nova copy"},
	{ID: "preserve-copy", Label: "Manter copy original e mudar cenário e avatar"},
}

type OrderGroup struct {
	ID               string                    `json:"id"`
	Format           string                    `json:"format"`
	ImageSources     *library.TakeImageSources `json:"imageSources,omitempty"`
	Count            int                       `json:"count"`
	VideoReferenceID string                    `json:"videoReferenceId,omitempty"`
	CloneMode        string                    `json:"cloneMode,omitempty"`
}

type OrderProduct struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Information string       `json:"information"`
	Materials   []string     `json:"materials"`
	ReferenceID string       `json:"referenceId"`
	Groups      []OrderGroup `json:"groups"`
}

const AgentPreparation = "agent-scenes/1"
const FlexiblePreparation = "agent-scenes/2"

func IsScenePreparation(mode string) bool {
	return mode == AgentPreparation || mode == FlexiblePreparation
}

type OrderDraft struct {
	PreparationMode string         `json:"preparationMode,omitempty"`
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Products        []OrderProduct `json:"products"`
	VideoModel      string         `json:"videoModel,omitempty"`
	ImageModel      string         `json:"imageModel,omitempty"`
}

type DispatchClosure struct {
	Note            string `json:"note"`
	At              int64  `json:"at"`
	OriginalMessage string `json:"originalMessage"`
}

type DispatchSummary struct {
	ID      string           `json:"id"`
	State   string           `json:"state"`
	Message string           `json:"message"`
	Closure *DispatchClosure `json:"closure,omitempty"`
}

type GenerationCounts struct {
	Images int `json:"images"`
	Videos int `json:"videos"`
}

type ModelReplacement struct {
	ID           string `json:"id"`
	ImageModel   string `json:"imageModel"`
	AuthorizedAt int64  `json:"authorizedAt"`
}

type OrderLease struct {
	Worker    string `json:"worker"`
	ExpiresAt int64  `json:"expiresAt"`
}

type Summary struct {
	PreparationMode     string `json:"preparationMode,omitempty"`
	PartiallyCompleted  bool   `json:"partiallyCompleted"`
	capturedPlan        []VariationPlanItem
	ID                  string               `json:"id"`
	Number              int                  `json:"number"`
	Cycle               int                  `json:"cycle"`
	Name                string               `json:"name"`
	State               string               `json:"state"`
	CreatedAt           int64                `json:"createdAt"`
	ArchivedAt          *int64               `json:"archivedAt"`
	Products            int                  `json:"products"`
	ImageModel          string               `json:"imageModel,omitempty"`
	VideoModel          string               `json:"videoModel,omitempty"`
	EffectiveImageModel string               `json:"effectiveImageModel,omitempty"`
	ProductItems        []OrderProduct       `json:"productItems"`
	Materials           []materials.Material `json:"materials"`
	Dispatches          []DispatchSummary    `json:"dispatches"`
	Counts              map[string]int       `json:"counts"`
	Clearable           bool                 `json:"clearable"`
	GenerationCounts    GenerationCounts     `json:"generationCounts"`
	ModelReplacement    *ModelReplacement    `json:"modelReplacement,omitempty"`
	Lease               *OrderLease          `json:"lease"`
	PreparationHash     *string              `json:"preparationHash"`
}

type Snapshot struct {
	Orders         []Summary `json:"orders"`
	DatabaseExists bool      `json:"databaseExists"`
}

type ClearResult struct {
	Cleared    int `json:"cleared"`
	NextNumber int `json:"nextNumber"`
}
