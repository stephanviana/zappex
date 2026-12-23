package flowexec

import "strings"

func extractProjectAssets(payload []any, projectID string) *ProjectAssets {
	headers, okH := sliceAt(payload, 1)
	media, okM := sliceAt(payload, 2)
	if !okH || !okM {
		return nil
	}
	titles := make(map[string]string)
	for _, raw := range headers {
		row, ok := raw.([]any)
		if !ok || !SameID(sliceGet(row, 4), projectID) {
			continue
		}
		opID, ok0 := ValidID(sliceGet(row, 0))
		meta, okMeta := sliceAt(row, 3)
		if !ok0 || !okMeta {
			continue
		}
		mediaID, okM := ValidID(sliceGet(meta, 4))
		if !okM {
			continue
		}
		if title, ok := sliceGet(meta, 0).(string); ok && !httpURLRe.MatchString(title) {
			if len(title) > 500 {
				title = title[:500]
			}
			titles[opID+":"+mediaID] = title
		}
	}

	found := make(map[string]ProjectAsset)
	order := make([]string, 0, len(media))
	skipped := false
	for _, raw := range media {
		rec, ok := raw.([]any)
		if !ok || !SameID(sliceGet(rec, 1), projectID) {
			skipped = true
			continue
		}
		mediaID, ok0 := ValidID(sliceGet(rec, 0))
		opID, ok2 := ValidID(sliceGet(rec, 2))
		if !ok0 || !ok2 {
			skipped = true
			continue
		}
		kind := "image"
		if isVideoRecord(rec) {
			kind = "video"
			if readyClipURL(rec) == "" {
				skipped = true
				continue
			}
		} else if imageAssetFromRecord(rec) == nil {
			skipped = true
			continue
		}
		key := strings.ToLower(mediaID)
		if prev, exists := found[key]; exists {
			if prev.Kind != kind || !SameID(prev.OperationID, opID) {
				return nil
			}
		} else {
			order = append(order, key)
		}
		found[key] = ProjectAsset{
			MediaID:     mediaID,
			OperationID: opID,
			Kind:        kind,
			Title:       titles[opID+":"+mediaID],
		}
	}
	assets := make([]ProjectAsset, 0, len(order))
	for _, k := range order {
		assets = append(assets, found[k])
	}
	return &ProjectAssets{Assets: assets, Skipped: skipped}
}
