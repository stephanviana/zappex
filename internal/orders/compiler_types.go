package orders

import (
	"flashflow/internal/library"
)

const (
	// LeaseTTLMs is the default duration (30 min) for an order preparation lease.
	LeaseTTLMs int64 = 30 * 60 * 1000
	// AuthTTLMs is the 24-hour authorization window matching dispatchCommandSchema.
	AuthTTLMs int64 = 86_400_000
	// MaxTakesPerDispatch is a technical limit per Flow project batch.
	MaxTakesPerDispatch = 18
)

// VariationPlanItem describes one expected creative variation within a product order.
type VariationPlanItem struct {
	ID               string `json:"id"`
	ProductID        string `json:"productId"`
	Name             string `json:"name"`
	Format           string `json:"format"`
	VideoReferenceID string `json:"videoReferenceId,omitempty"`
	CloneMode        string `json:"cloneMode,omitempty"`
}

// CreativeImage defines prompt settings for generating one vertical 9:16 keyframe.
type CreativeImage struct {
	Prompt         string `json:"prompt"`
	NegativePrompt string `json:"negative_prompt"`
	AspectRatio    string `json:"aspect_ratio"`
}

// TakeCopy defines spoken script lines for the three takes of one variation.
type TakeCopy struct {
	Hook string `json:"hook"`
	Body string `json:"body"`
	CTA  string `json:"cta"`
}

// CloneScene defines a unique visual scene generated during video cloning.
type CloneScene struct {
	ID    string        `json:"id"`
	Image CreativeImage `json:"image"`
}

// CloneTakeScenes associates hook, body, and cta takes to scene IDs.
type CloneTakeScenes struct {
	Hook string `json:"hook"`
	Body string `json:"body"`
	CTA  string `json:"cta"`
}

// CloneScenePlan plans unique scene generation and reuse across cloned takes.
type CloneScenePlan struct {
	Scenes []CloneScene    `json:"scenes"`
	Takes  CloneTakeScenes `json:"takes"`
}

// CloneVideoPlan captures audio transcript, analysis, scene plan, and directions for clone format.
type SceneTranscript struct {
	ID   string `json:"id"`
	Copy string `json:"copy"`
}

type CloneVideoPlan struct {
	SceneTranscript []SceneTranscript `json:"sceneTranscript,omitempty"`
	ImageStrategy   string            `json:"imageStrategy,omitempty"`
	MaterialID      string            `json:"materialId"`
	Mode            string            `json:"mode"`
	ScenePlan       *CloneScenePlan   `json:"scenePlan,omitempty"`
	Transcript      *TakeCopy         `json:"transcript,omitempty"`
	Analysis        string            `json:"analysis"`
	Directions      TakeCopy          `json:"directions"`
}

// PreparedVariation is the authored creative payload for one video variation.
type PreparedVariation struct {
	Scenes         []Scene                   `json:"scenes,omitempty"`
	ID             string                    `json:"id"`
	Name           string                    `json:"name"`
	Format         string                    `json:"format"`
	ImageSources   *library.TakeImageSources `json:"imageSources,omitempty"`
	HookImage      *CreativeImage            `json:"hookImage,omitempty"`
	PresenterImage *CreativeImage            `json:"presenterImage,omitempty"`
	CTAImage       *CreativeImage            `json:"ctaImage,omitempty"`
	CloneVideo     *CloneVideoPlan           `json:"cloneVideo,omitempty"`
	Copy           TakeCopy                  `json:"copy"`
}

// PreparedProduct groups prepared variations for one product row.
type PreparedProduct struct {
	ID         string              `json:"id"`
	Variations []PreparedVariation `json:"variations"`
}

// OrderPublication is published by an agent holding a valid preparation lease.
type OrderPublication struct {
	LeaseID         string               `json:"leaseId"`
	LibraryRevision string               `json:"libraryRevision"`
	Products        []PreparedProduct    `json:"products"`
	Execution       *OrderExecutionInput `json:"execution,omitempty"`
}

// OrderExecutionInput authorizes immediate dispatch when execute=true.
type OrderExecutionInput struct {
	ClientID       string `json:"clientId"`
	UserAuthorized bool   `json:"userAuthorized"`
}

// InstructionFile pairs a captured library path with its Markdown/JSON text.
type InstructionFile struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// LibraryContext is delivered to the preparing agent once claimed.
type LibraryContext struct {
	Revision     string                   `json:"revision"`
	Instructions []InstructionFile        `json:"instructions"`
	Rules        string                   `json:"rules"`
	Formats      []library.CatalogueEntry `json:"formats"`
}

// ClaimResult is returned by Claim and Heartbeat operations.
type ClaimResult struct {
	LeaseID string  `json:"leaseId"`
	Order   Summary `json:"order"`
}

// AutoRetryStatus mirrors order_auto_retry_authorizations state for an order.
type AutoRetryStatus struct {
	Enabled      bool   `json:"enabled"`
	PolicyID     string `json:"policyId,omitempty"`
	AuthorizedAt *int64 `json:"authorizedAt,omitempty"`
	ExpiresAt    *int64 `json:"expiresAt,omitempty"`
}
