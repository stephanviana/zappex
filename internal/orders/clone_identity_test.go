package orders

import (
	"github.com/google/uuid"
	"testing"
	"zappex/internal/library"
)

func TestCloneOriginsKeepTheirIdentityAndVideoContract(t *testing.T) {
	image, video := uuid.NewString(), uuid.NewString()
	catalogue := []library.CatalogueEntry{{ID: "official/clone", LegacyID: "clone"}, {ID: "personal/clone"}}
	for _, format := range []string{"clone", "official/clone", "personal/clone"} {
		t.Run(format, func(t *testing.T) {
			draft := OrderDraft{ID: uuid.NewString(), Name: "Clone", Products: []OrderProduct{{ID: uuid.NewString(), Name: "Product", ReferenceID: image, Materials: []string{image, video}, Groups: []OrderGroup{{ID: uuid.NewString(), Format: format, Count: 1, VideoReferenceID: video, CloneMode: "preserve-copy"}}}}}
			normalized, err := ValidateAndNormalizeDraft(draft, catalogue)
			if err != nil || normalized.Products[0].Groups[0].Format != format {
				t.Fatal(normalized, err)
			}
			draft.Products[0].Groups[0].VideoReferenceID = ""
			if _, err := ValidateAndNormalizeDraft(draft, catalogue); err == nil {
				t.Fatal("clone without MP4 accepted")
			}
		})
	}
}
