package flowexec

import (
	"strings"
	"unicode"
)

func parseModelCatalog(payload []any) *FlowModelCatalog {
	config, ok := sliceAt(payload, 0)
	if !ok {
		return nil
	}
	vidList, vok := sliceAt(config, 4)
	imgList, iok := sliceAt(config, 5)
	if !vok || !iok {
		return nil
	}
	models := make([]FlowModelFamily, 0, len(imgList)+len(vidList))
	for _, raw := range imgList {
		fam, ok := parseCatalogFamily(raw, "image")
		if !ok {
			return nil
		}
		models = append(models, fam)
	}
	for _, raw := range vidList {
		fam, ok := parseCatalogFamily(raw, "video")
		if !ok {
			return nil
		}
		models = append(models, fam)
	}
	if len(models) == 0 || len(models) > 128 {
		return nil
	}
	return &FlowModelCatalog{Models: models}
}

func parseCatalogFamily(raw any, kind string) (FlowModelFamily, bool) {
	arr, ok := raw.([]any)
	if !ok {
		return FlowModelFamily{}, false
	}
	usagesRaw, ok := sliceAt(arr, 1)
	if !ok || len(usagesRaw) == 0 || len(usagesRaw) > 256 {
		return FlowModelFamily{}, false
	}
	id, ok := sliceGet(arr, 3).(string)
	if !ok || !modelKeyPattern.MatchString(id) {
		return FlowModelFamily{}, false
	}
	displayRaw, _ := sliceGet(arr, 0).(string)
	display := strings.TrimSpace(strings.TrimLeftFunc(displayRaw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}))
	if display == "" || len(display) > 160 {
		return FlowModelFamily{}, false
	}
	avail, _ := sliceGet(arr, 2).(bool)
	aliases := []string{}
	if aliasesRaw, ok := sliceAt(arr, 4); ok {
		for _, a := range aliasesRaw {
			sub, ok := a.([]any)
			if !ok {
				return FlowModelFamily{}, false
			}
			label, ok := sliceGet(sub, 0).(string)
			if !ok || strings.TrimSpace(label) == "" {
				return FlowModelFamily{}, false
			}
			aliases = append(aliases, strings.TrimSpace(label))
		}
	}
	usages := make([]FlowModelUsage, 0, len(usagesRaw))
	for _, u := range usagesRaw {
		sub, ok := u.([]any)
		if !ok {
			return FlowModelFamily{}, false
		}
		uid, ok := sliceGet(sub, 0).(string)
		if !ok || !modelKeyPattern.MatchString(uid) {
			return FlowModelFamily{}, false
		}
		entry := FlowModelUsage{ID: uid}
		if dRaw := sliceGet(sub, 16); dRaw != nil {
			dur, ok := intValue(dRaw)
			if !ok || dur <= 0 || dur > 600 {
				return FlowModelFamily{}, false
			}
			entry.Duration = &dur
		}
		usages = append(usages, entry)
	}
	return FlowModelFamily{
		Kind:        kind,
		ID:          id,
		DisplayName: display,
		Available:   avail,
		Aliases:     aliases,
		Usages:      usages,
	}, true
}
