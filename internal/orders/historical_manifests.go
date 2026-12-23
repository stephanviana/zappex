package orders

import (
	"flashflow/internal/batches"
	"flashflow/internal/security"
)

func historicalCommands(order Summary, p frozenPlan, client string, now int64) ([]batches.DispatchCommand, error) {
	p.References = nil
	for _, manifest := range p.Manifests {
		refs := []batches.ApprovedReference{}
		seen := map[string]bool{}
		for _, take := range manifest.Tasks {
			if seen[take.Reference] {
				continue
			}
			found := false
			for _, material := range order.Materials {
				if MaterialFilename(material) == take.Reference && material.Available {
					refs = append(refs, batches.ApprovedReference{Path: take.Reference, SHA256: material.SHA256, Size: material.Size})
					found = true
					break
				}
			}
			if !found {
				return nil, security.Conflict("Referência histórica indisponível. Preserve a preparação original.")
			}
			seen[take.Reference] = true
		}
		p.References = append(p.References, refs)
	}
	return p.commands(order, client, now)
}
