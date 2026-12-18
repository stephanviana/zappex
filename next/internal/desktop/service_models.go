package desktop

import (
	"context"
	"time"

	"flow-batch-automator/desktop/internal/browser"
	"flow-batch-automator/desktop/internal/flowexec"
	"flow-batch-automator/desktop/internal/orders"
)

type ModelsSnapshot struct {
	ImageModels []orders.ModelOption `json:"imageModels"`
	VideoModels []orders.ModelOption `json:"videoModels"`
}

// ListModels reads the active session without changing selectors or generating media.
func (s *Service) ListModels() (ModelsSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	snapshot := ModelsSnapshot{ImageModels: []orders.ModelOption{}, VideoModels: []orders.ModelOption{}}
	err := s.flow.WithPage(ctx, false, func(page *browser.PageSession) error {
		catalogue, err := flowexec.ReadModelCatalog(ctx, page)
		if err != nil {
			return err
		}
		for _, family := range catalogue.Models {
			if !family.Available {
				continue
			}
			supported := orders.ImageModels
			if family.Kind == "video" {
				supported = orders.VideoModels
			}
			for _, option := range supported {
				for _, usage := range family.Usages {
					if usage.ID != option.ID {
						continue
					}
					if family.Kind == "image" {
						snapshot.ImageModels = append(snapshot.ImageModels, option)
					} else {
						snapshot.VideoModels = append(snapshot.VideoModels, option)
					}
					break
				}
			}
		}
		return nil
	})
	return snapshot, err
}
