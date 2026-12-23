package flowexec

import (
	"net/url"
	"strings"
)

type imageIdentity struct {
	mediaID     string
	operationID string
	fileID      string
	imageURL    string
}

func (i imageIdentity) matches(id any) bool {
	return SameID(i.mediaID, id) || SameID(i.operationID, id) || SameID(i.fileID, id)
}

func imageAssetFromRecord(record []any) *imageIdentity {
	container, ok := sliceAt(record, 6)
	if !ok || isVideoRecord(record) {
		return nil
	}
	dims, okDims := sliceAt(container, 2)
	if !okDims || len(dims) < 2 {
		return nil
	}
	for i := 0; i < 2; i++ {
		if n, ok := intValue(dims[i]); !ok || n <= 0 {
			return nil
		}
	}
	mediaID, ok0 := ValidID(sliceGet(record, 0))
	opID, ok2 := ValidID(sliceGet(record, 2))
	if !ok0 || !ok2 {
		return nil
	}
	var imgURL string
	if detail, ok := sliceAt(container, 0); ok {
		imgURL = CDNURL(sliceGet(detail, 13), "image")
	} else if sliceGet(container, 0) == nil {
		if imported, ok := sliceAt(container, 1); ok {
			if zero, ok := intValue(sliceGet(imported, 4)); ok && zero == 0 {
				imgURL = CDNURL(sliceGet(imported, 3), "image")
			}
		}
	}
	if imgURL == "" {
		return nil
	}
	out := &imageIdentity{mediaID: mediaID, operationID: opID, imageURL: imgURL}
	if u, err := url.Parse(imgURL); err == nil && strings.HasPrefix(u.Path, "/image/") {
		out.fileID = strings.TrimPrefix(u.Path, "/image/")
	}
	return out
}

func isHeader(record []any, projectID string) bool {
	_, ok3 := sliceAt(record, 3)
	return SameID(sliceGet(record, 4), projectID) && ok3
}

func uniqueImage(images []imageIdentity) (imageIdentity, bool) {
	if len(images) == 0 {
		return imageIdentity{}, false
	}
	first := images[0]
	for _, entry := range images[1:] {
		if !SameID(first.mediaID, entry.mediaID) || !SameID(first.operationID, entry.operationID) || first.imageURL != entry.imageURL {
			return imageIdentity{}, false
		}
	}
	return first, true
}

func scopedImageAssets(records [][]any, projectID string) []imageIdentity {
	var headers [][]any
	for _, r := range records {
		if isHeader(r, projectID) {
			headers = append(headers, r)
		}
	}
	var out []imageIdentity
	for _, r := range records {
		asset := imageAssetFromRecord(r)
		if asset == nil {
			continue
		}
		if SameID(sliceGet(r, 1), projectID) {
			out = append(out, *asset)
			continue
		}
		if sliceGet(r, 1) == nil {
			matchedHeader := false
			for _, h := range headers {
				if SameID(sliceGet(h, 0), asset.operationID) {
					matchedHeader = true
					break
				}
				if meta, ok := sliceAt(h, 3); ok && SameID(sliceGet(h, 0), asset.mediaID) && SameID(sliceGet(meta, 4), asset.operationID) {
					matchedHeader = true
					break
				}
			}
			if matchedHeader {
				out = append(out, *asset)
			}
		}
	}
	return out
}

func hasForeignProject(records [][]any, projectID string) bool {
	for _, r := range records {
		if _, ok := ValidID(sliceGet(r, 1)); ok && !SameID(sliceGet(r, 1), projectID) {
			return true
		}
		if _, ok3 := sliceAt(r, 3); ok3 {
			if _, ok4 := ValidID(sliceGet(r, 4)); ok4 && !SameID(sliceGet(r, 4), projectID) {
				return true
			}
		}
	}
	return false
}

func hasImageCDNURL(v any, depth int) bool {
	if depth > 6 {
		return false
	}
	if CDNURL(v, "image") != "" {
		return true
	}
	arr, ok := v.([]any)
	if !ok {
		return false
	}
	for _, item := range arr {
		if hasImageCDNURL(item, depth+1) {
			return true
		}
	}
	return false
}

func readGeneratedImage(records [][]any, projectID string) (FlowRPCValue, bool) {
	allowUnscoped := !hasForeignProject(records, projectID)
	type recAsset struct {
		rec   []any
		asset imageIdentity
	}
	var structured []recAsset
	for _, r := range records {
		if a := imageAssetFromRecord(r); a != nil {
			structured = append(structured, recAsset{r, *a})
		}
	}
	if len(structured) > 0 {
		candidates := scopedImageAssets(records, projectID)
		if len(candidates) == 0 && allowUnscoped {
			for _, item := range structured {
				if sliceGet(item.rec, 1) == nil {
					candidates = append(candidates, item.asset)
				}
			}
		}
		if img, ok := uniqueImage(candidates); ok {
			id := img.mediaID
			return FlowRPCValue{MediaID: &id}, true
		}
		return FlowRPCValue{}, false
	}
	var fallback []imageIdentity
	for _, r := range records {
		id0, ok0 := ValidID(sliceGet(r, 0))
		id2, ok2 := ValidID(sliceGet(r, 2))
		if !ok0 || !ok2 {
			continue
		}
		if !(SameID(sliceGet(r, 1), projectID) || (allowUnscoped && sliceGet(r, 1) == nil)) {
			continue
		}
		if hasImageCDNURL(sliceGet(r, 6), 0) || hasImageCDNURL(sliceGet(r, 5), 0) {
			fallback = append(fallback, imageIdentity{mediaID: id0, operationID: id2})
		}
	}
	if img, ok := uniqueImage(fallback); ok {
		id := img.mediaID
		return FlowRPCValue{MediaID: &id}, true
	}
	for _, r := range records {
		for _, v := range r {
			if rawURL := CDNURL(v, "image"); rawURL != "" {
				if u, err := url.Parse(rawURL); err == nil && strings.HasPrefix(u.Path, "/image/") {
					id := strings.TrimPrefix(u.Path, "/image/")
					return FlowRPCValue{MediaID: &id}, true
				}
			}
		}
	}
	return FlowRPCValue{}, false
}

func locateProjectImage(records [][]any, req FlowRPCRequest) FlowRPCValue {
	var matching []imageIdentity
	for _, a := range scopedImageAssets(records, req.ProjectID) {
		if a.matches(req.SourceMediaID) {
			matching = append(matching, a)
		}
	}
	if len(matching) == 0 {
		for _, r := range records {
			id0, ok0 := ValidID(sliceGet(r, 0))
			if !ok0 {
				continue
			}
			var cand []imageIdentity
			if SameID(sliceGet(r, 1), req.ProjectID) && len(r) == 7 {
				id2, ok2 := ValidID(sliceGet(r, 2))
				_, ok5 := sliceAt(r, 5)
				if ok2 && ok5 {
					cand = append(cand, imageIdentity{mediaID: id2, operationID: id0})
				}
			}
			if isHeader(r, req.ProjectID) {
				if meta, ok := sliceAt(r, 3); ok {
					if m4, ok4 := ValidID(sliceGet(meta, 4)); ok4 {
						if b, isBool := sliceGet(meta, 2).(bool); isBool && !b {
							cand = append(cand, imageIdentity{mediaID: m4, operationID: m4})
						} else if sliceGet(meta, 2) == nil {
							cand = append(cand, imageIdentity{mediaID: id0, operationID: m4})
						}
					}
				}
			}
			for _, c := range cand {
				if c.matches(req.SourceMediaID) {
					matching = append(matching, c)
				}
			}
		}
	}
	if img, ok := uniqueImage(matching); ok {
		found := true
		id := img.mediaID
		return FlowRPCValue{
			SourceFound: &found,
			MediaID:     &id,
			OperationID: img.operationID,
			ImageURL:    img.imageURL,
		}
	}
	found := false
	return FlowRPCValue{SourceFound: &found}
}

func readProjectImage(records [][]any, req FlowRPCRequest) FlowRPCValue {
	availFalse := false
	unavailable := FlowRPCValue{ImageAvailable: &availFalse}

	var matching []imageIdentity
	for _, a := range scopedImageAssets(records, req.ProjectID) {
		if a.matches(req.OperationID) && a.matches(req.MediaID) {
			matching = append(matching, a)
		}
	}
	if img, ok := uniqueImage(matching); ok {
		availTrue := true
		id := img.mediaID
		return FlowRPCValue{MediaID: &id, ImageAvailable: &availTrue, ImageURL: img.imageURL}
	}

	for _, r := range records {
		if _, ok := ValidID(sliceGet(r, 0)); ok {
			if _, ok6 := sliceAt(r, 6); ok6 || isVideoRecord(r) {
				return unavailable
			}
		}
	}
	var generations [][]any
	for _, r := range records {
		_, ok0 := ValidID(sliceGet(r, 0))
		_, ok1 := ValidID(sliceGet(r, 1))
		_, ok2 := ValidID(sliceGet(r, 2))
		_, ok5 := sliceAt(r, 5)
		if ok0 && ok1 && ok2 && ok5 {
			generations = append(generations, r)
		}
	}
	if len(generations) > 0 {
		var imgs []imageIdentity
		for _, r := range generations {
			if !SameID(sliceGet(r, 1), req.ProjectID) || len(r) != 7 {
				continue
			}
			r0, r2 := sliceGet(r, 0), sliceGet(r, 2)
			if !(SameID(r0, req.OperationID) || SameID(r0, req.MediaID)) || !(SameID(r2, req.OperationID) || SameID(r2, req.MediaID)) {
				continue
			}
			r5, _ := sliceAt(r, 5)
			if u := uniqueImageURLFromSlice(r5); u != "" || anyImageCDN(r5) {
				imgs = append(imgs, imageIdentity{
					operationID: r0.(string),
					mediaID:     r2.(string),
					imageURL:    u,
				})
			}
		}
		if img, ok := uniqueImage(imgs); ok {
			availTrue := true
			id := img.mediaID
			return FlowRPCValue{MediaID: &id, ImageAvailable: &availTrue, ImageURL: img.imageURL}
		}
		return unavailable
	}
	for _, r := range records {
		if _, ok := ValidID(sliceGet(r, 0)); ok {
			if _, ok3 := sliceAt(r, 3); ok3 {
				if _, ok4 := ValidID(sliceGet(r, 4)); ok4 {
					return unavailable
				}
			}
		}
	}
	var urls []any
	for _, r := range records {
		for _, v := range r {
			if raw := CDNURL(v, "image"); raw != "" {
				if u, err := url.Parse(raw); err == nil && strings.HasPrefix(u.Path, "/image/") {
					if SameID(strings.TrimPrefix(u.Path, "/image/"), req.MediaID) {
						urls = append(urls, raw)
					}
				}
			}
		}
	}
	if imgURL := uniqueImageURLFromSlice(urls); imgURL != "" && req.MediaID != "" {
		availTrue := true
		id := req.MediaID
		return FlowRPCValue{MediaID: &id, ImageAvailable: &availTrue, ImageURL: imgURL}
	}
	return unavailable
}

func uniqueImageURLFromSlice(vals []any) string {
	seen := make(map[string]struct{})
	var last string
	for _, v := range vals {
		if raw := CDNURL(v, "image"); raw != "" {
			seen[raw] = struct{}{}
			last = raw
		}
	}
	if len(seen) == 1 {
		return last
	}
	return ""
}

func anyImageCDN(vals []any) bool {
	for _, v := range vals {
		if CDNURL(v, "image") != "" {
			return true
		}
	}
	return false
}
