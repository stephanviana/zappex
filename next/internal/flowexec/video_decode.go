package flowexec

func decodeListingValue(records [][]any, req FlowRPCRequest) FlowRPCValue {
	if req.OperationID == "" {
		return FlowRPCValue{Ready: true}
	}
	out := FlowRPCValue{}
	if gen := matchingGeneration(records, req); gen != nil && isVideoRecord(gen) {
		out = extractComplaint(gen)
		out.OperationID, _ = ValidID(sliceGet(gen, 0))
		if id, ok := ValidID(sliceGet(gen, 2)); ok {
			out.MediaID = &id
		}
		out.VideoURL = readyClipURL(gen)
	}
	sourceFound := false
	sourceOpID := ""
	for _, r := range records {
		if isGeneration(r, req.ProjectID) && !isVideoRecord(r) &&
			(SameID(sliceGet(r, 0), req.SourceMediaID) || SameID(sliceGet(r, 2), req.SourceMediaID)) {
			sourceFound = true
			sourceOpID, _ = ValidID(sliceGet(r, 0))
		}
		meta, okMeta := sliceAt(r, 3)
		if !okMeta || (!SameID(sliceGet(r, 4), req.ProjectID) && sliceGet(r, 4) != nil) {
			continue
		}
		b2, isBool := sliceGet(meta, 2).(bool)
		if !(isBool && b2) && (SameID(sliceGet(r, 0), req.SourceMediaID) || SameID(sliceGet(meta, 4), req.SourceMediaID)) {
			sourceFound = true
			if sliceGet(meta, 2) == nil {
				if id, ok := ValidID(sliceGet(meta, 4)); ok {
					sourceOpID = id
				}
			}
		}
		legacyMatch := isBool && b2 && (SameID(sliceGet(r, 0), req.OperationID) || SameID(sliceGet(meta, 5), req.OperationID))
		currentMatch := sliceGet(meta, 2) == nil && (SameID(sliceGet(r, 0), req.OperationID) || SameID(sliceGet(meta, 4), req.OperationID))
		if out.MediaID == nil {
			if _, ok0 := ValidID(sliceGet(r, 0)); ok0 {
				if m4, ok4 := ValidID(sliceGet(meta, 4)); ok4 && (legacyMatch || currentMatch) {
					if legacyMatch {
						out = FlowRPCValue{MediaID: &m4}
					} else {
						r0, _ := ValidID(sliceGet(r, 0))
						out = FlowRPCValue{MediaID: &r0, OperationID: m4}
					}
				}
			}
		}
	}
	if req.SourceMediaID != "" {
		out.SourceFound = &sourceFound
		out.SourceOperationID = sourceOpID
	}
	return out
}

func decodeMediaValue(records [][]any, req FlowRPCRequest) FlowRPCValue {
	if gen := matchingGeneration(records, req); gen != nil {
		out := extractComplaint(gen)
		out.OperationID, _ = ValidID(sliceGet(gen, 0))
		if id, ok := ValidID(sliceGet(gen, 2)); ok {
			out.MediaID = &id
		}
		if req.SourceMediaID != "" {
			if det, ok5 := sliceAt(gen, 5); ok5 {
				if inp, ok6 := sliceAt(det, 6); ok6 {
					if refs, ok1 := sliceAt(inp, 1); ok1 {
						found := false
						for _, row := range collectArrays(refs) {
							for _, v := range row {
								if SameID(v, req.SourceMediaID) {
									found = true
								}
							}
						}
						out.SourceFound = &found
					}
				}
			}
		}
		if arm, ok := videoArm(gen); ok {
			out.VideoURL = CDNURL(sliceGet(arm, 8), "video")
		}
		return out
	}

	target := req.OperationID
	if target == "" {
		target = req.MediaID
	}
	for _, r := range records {
		if SameID(sliceGet(r, 0), target) && sliceGet(r, 1) == nil && sliceGet(r, 2) == nil {
			if _, ok5 := sliceAt(r, 5); ok5 {
				out := extractComplaint(r)
				out.OperationID, _ = ValidID(sliceGet(r, 0))
				if req.MediaID != "" {
					id := req.MediaID
					out.MediaID = &id
				}
				return out
			}
		}
	}
	for _, r := range records {
		_, ok0 := ValidID(sliceGet(r, 0))
		_, ok1 := ValidID(sliceGet(r, 1))
		_, ok2 := ValidID(sliceGet(r, 2))
		_, ok5 := sliceAt(r, 5)
		if ok0 && ok1 && ok2 && ok5 {
			var mid *string
			if req.MediaID != "" {
				id := req.MediaID
				mid = &id
			}
			return FlowRPCValue{MediaID: mid}
		}
	}
	var mid *string
	if req.MediaID != "" {
		id := req.MediaID
		mid = &id
	}
	for _, r := range records {
		for _, cand := range r {
			if rawURL := CDNURL(cand, "video"); rawURL != "" && req.MediaID != "" {
				if _, ok := ValidID(req.MediaID); ok {
					return FlowRPCValue{MediaID: mid, VideoURL: rawURL}
				}
			}
		}
	}
	return FlowRPCValue{MediaID: mid}
}

func readNativeVideo(records [][]any, req FlowRPCRequest) (FlowRPCValue, bool) {
	switch req.RPCID {
	case "Zzl0ze":
		return decodeListedNativeVideo(records, req), true
	case "eb1hJf", "jwpduf", "as29s":
		return decodeNativeGeneration(records, req)
	default:
		return FlowRPCValue{}, false
	}
}

func decodeNativeGeneration(records [][]any, req FlowRPCRequest) (FlowRPCValue, bool) {
	target := req.OperationID
	if req.RPCID == "as29s" {
		target = req.MediaID
	}
	if req.RPCID != "eb1hJf" && target == "" {
		return FlowRPCValue{}, false
	}
	var candidates [][]any
	for _, r := range records {
		if !isGeneration(r, req.ProjectID) {
			continue
		}
		if target != "" && !SameID(sliceGet(r, 0), target) {
			continue
		}
		c := extractComplaint(r)
		if isVideoRecord(r) || (c.OutcomeCode != nil && *c.OutcomeCode == 4) {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return FlowRPCValue{}, false
	}
	first := candidates[0]
	for _, row := range candidates[1:] {
		if !SameID(sliceGet(row, 0), sliceGet(first, 0)) {
			return FlowRPCValue{}, false
		}
	}
	id, _ := ValidID(sliceGet(first, 0))
	opID := req.OperationID
	if opID == "" {
		opID = id
	}
	out := extractComplaint(first)
	out.OperationID = opID
	if id != "" {
		out.MediaID = &id
	}
	if req.RPCID != "eb1hJf" {
		out.VideoURL = readyClipURL(first)
	}
	return out, true
}

func decodeListedNativeVideo(records [][]any, req FlowRPCRequest) FlowRPCValue {
	if req.OperationID == "" {
		return FlowRPCValue{}
	}
	if gen, ok := decodeNativeGeneration(records, req); ok {
		return gen
	}
	for _, r := range records {
		if !SameID(sliceGet(r, 4), req.ProjectID) {
			continue
		}
		meta, okMeta := sliceAt(r, 3)
		if !okMeta {
			continue
		}
		m4, ok4 := ValidID(sliceGet(meta, 4))
		if !ok4 {
			continue
		}
		if b, isBool := sliceGet(meta, 2).(bool); isBool && !b {
			continue
		}
		matched := SameID(m4, req.OperationID)
		if b, isBool := sliceGet(meta, 2).(bool); isBool && b {
			matched = matched || SameID(sliceGet(r, 0), req.OperationID) || SameID(sliceGet(meta, 5), req.OperationID)
		}
		if matched {
			return FlowRPCValue{OperationID: req.OperationID, MediaID: &m4}
		}
	}
	return FlowRPCValue{}
}
