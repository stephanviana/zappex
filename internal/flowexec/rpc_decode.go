package flowexec

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	idPattern          = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	uuidPattern        = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	modelKeyPattern    = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,128}$`)
	asbPathPattern     = regexp.MustCompile(`^/asb/[a-zA-Z0-9_-]+(?:=[a-zA-Z0-9_,=-]+)?$`)
	flowContentImageRe = regexp.MustCompile(`^/image/[a-zA-Z0-9_-]+$`)
	flowContentVideoRe = regexp.MustCompile(`^/video/[a-zA-Z0-9_-]+$`)
	httpURLRe          = regexp.MustCompile(`(?i)https?://`)
)

// FlowRPCRequest parameterizes a Google Flow batchexecute RPC read or observation decode.
type FlowRPCRequest struct {
	RPCID         string `json:"rpcId"`
	ProjectID     string `json:"projectId"`
	MediaID       string `json:"mediaId,omitempty"`
	OperationID   string `json:"operationId,omitempty"`
	SourceMediaID string `json:"sourceMediaId,omitempty"`
	MediaKind     string `json:"mediaKind,omitempty"`
	Payload       []any  `json:"payload,omitempty"`
}

// FlowModelUsage defines a selectable model usage entry from HTrJv.
type FlowModelUsage struct {
	ID       string `json:"id"`
	Duration *int   `json:"duration,omitempty"`
}

// FlowModelFamily describes a model family exposed in Google Flow settings.
type FlowModelFamily struct {
	Kind        string           `json:"kind"`
	ID          string           `json:"id"`
	DisplayName string           `json:"displayName"`
	Available   bool             `json:"available"`
	Aliases     []string         `json:"aliases"`
	Usages      []FlowModelUsage `json:"usages"`
}

// FlowModelCatalog holds parsed image and video model families returned by HTrJv.
type FlowModelCatalog struct {
	Models []FlowModelFamily `json:"models"`
}

// ProjectAsset summarizes one media asset inside a Google Flow project.
type ProjectAsset struct {
	MediaID     string `json:"mediaId"`
	OperationID string `json:"operationId,omitempty"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
}

// ProjectAssets holds assets extracted from a project listing RPC.
type ProjectAssets struct {
	Assets  []ProjectAsset `json:"assets"`
	Skipped bool           `json:"skipped"`
}

// FlowRPCValue holds normalized fields extracted from any Flow RPC payload.
type FlowRPCValue struct {
	OperationID       string            `json:"operationId,omitempty"`
	MediaID           *string           `json:"mediaId,omitempty"`
	SourceFound       *bool             `json:"sourceFound,omitempty"`
	SourceOperationID string            `json:"sourceOperationId,omitempty"`
	ImageAvailable    *bool             `json:"imageAvailable,omitempty"`
	ImageURL          string            `json:"imageUrl,omitempty"`
	VideoURL          string            `json:"videoUrl,omitempty"`
	OutcomeCode       *int              `json:"outcomeCode,omitempty"`
	Complaint         string            `json:"complaint,omitempty"`
	Status            string            `json:"status,omitempty"`
	Ready             bool              `json:"ready,omitempty"`
	ProjectID         string            `json:"projectId,omitempty"`
	ProjectTitle      string            `json:"projectTitle,omitempty"`
	ProjectAssets     *ProjectAssets    `json:"projectAssets,omitempty"`
	ModelCatalog      *FlowModelCatalog `json:"modelCatalog,omitempty"`
}

// ValidID verifies safe alphanumeric/underscore/hyphen Flow identifiers.
func ValidID(v any) (string, bool) {
	s, ok := v.(string)
	if !ok || !idPattern.MatchString(s) {
		return "", false
	}
	return s, true
}

// SameID performs case-insensitive ValidID equality.
func SameID(left, right any) bool {
	ls, lok := ValidID(left)
	rs, rok := ValidID(right)
	return lok && rok && strings.EqualFold(ls, rs)
}

// CDNURL validates safe HTTPS Flow CDN image or video URLs without query parameters on /asb/.
func CDNURL(v any, kind string) string {
	s, ok := v.(string)
	if !ok || s == "" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Port() != "" || u.User != nil || u.Fragment != "" {
		return ""
	}
	if u.Hostname() == "flow-content.google" {
		if (kind == "image" && flowContentImageRe.MatchString(u.Path)) ||
			(kind == "video" && flowContentVideoRe.MatchString(u.Path)) {
			return s
		}
		return ""
	}
	if u.RawQuery == "" && (u.Hostname() == "lh3.googleusercontent.com" || u.Hostname() == "flow.google.com") && asbPathPattern.MatchString(u.Path) {
		return s
	}
	return ""
}

// DecodeEnvelope parses the batchexecute streaming/multiline JSON lines and locates rpcId's wrb.fr payload.
func DecodeEnvelope(text, rpcID string) ([]any, error) {
	if len(text) > 32_000_000 {
		return nil, NewExecutionError("flow_response_large", "A resposta do Flow excedeu o limite de leitura.", false, false)
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "[") {
			continue
		}
		var entries []any
		if json.Unmarshal([]byte(trimmed), &entries) != nil {
			continue
		}
		for _, rawEntry := range entries {
			entry, ok := rawEntry.([]any)
			if !ok || len(entry) < 3 {
				continue
			}
			tag, _ := entry[0].(string)
			id, _ := entry[1].(string)
			if tag != "wrb.fr" || id != rpcID {
				continue
			}
			var errBlob []byte
			if len(entry) > 5 && entry[5] != nil {
				errBlob, _ = json.Marshal(entry[5])
			}
			errStr := string(errBlob)
			activity := strings.ToUpper(errStr)
			if strings.Contains(activity, "UNUSUAL_ACTIVITY") || strings.Contains(activity, "UNUSUAL ACTIVITY") {
				confirmed := strings.Contains(errStr, "PUBLIC_ERROR_UNUSUAL_ACTIVITY") && entry[2] == nil && (rpcID == "maseQ" || rpcID == "ogiZ0b" || rpcID == "eb1hJf")
				return nil, NewExecutionError("flow_unusual_activity", "O Flow sinalizou atividade incomum. Confira a sessão e o resultado no projeto antes de decidir sobre a retomada.", false, confirmed)
			}
			if strings.Contains(errStr, "PUBLIC_ERROR_UNSAFE_GENERATION") {
				return nil, NewExecutionError("flow_unsafe_generation", "O Flow recusou o conteúdo deste take. Solicite revisão no chat.", false, true)
			}
			innerJSON, ok := entry[2].(string)
			if !ok {
				break
			}
			var payload []any
			if json.Unmarshal([]byte(innerJSON), &payload) == nil {
				return payload, nil
			}
		}
	}
	return nil, NewExecutionError("flow_response_invalid", "O Flow não confirmou a operação enviada. Confira o projeto antes de qualquer repetição.", false, false)
}

// ReadFlowPayload normalizes parsed JSON arrays from Google Flow RPC replies into FlowRPCValue.
func ReadFlowPayload(req FlowRPCRequest, payload []any) (FlowRPCValue, error) {
	if req.RPCID == "Zzl0ze" && req.MediaKind == "assets" {
		assets := extractProjectAssets(payload, req.ProjectID)
		if assets == nil {
			return FlowRPCValue{}, NewExecutionError("flow_listing_invalid", "Listagem de mídias incompatível ou ambígua.", false, false)
		}
		return FlowRPCValue{ProjectAssets: assets}, nil
	}

	records := collectArrays(payload)
	switch {
	case req.RPCID == "HTrJv":
		cat := parseModelCatalog(payload)
		if cat != nil {
			return FlowRPCValue{ModelCatalog: cat}, nil
		}
	case req.MediaKind == "video":
		if val, ok := readNativeVideo(records, req); ok {
			return val, nil
		}
	case req.RPCID == "Zzl0ze" && req.MediaKind == "image":
		return locateProjectImage(records, req), nil
	case req.RPCID == "as29s" && req.MediaKind == "image":
		return readProjectImage(records, req), nil
	case req.RPCID == "Zzl0ze":
		return decodeListingValue(records, req), nil
	case req.RPCID == "ogiZ0b":
		if val, ok := readGeneratedImage(records, req.ProjectID); ok {
			return val, nil
		}
	case req.RPCID == "as29s":
		return decodeMediaValue(records, req), nil
	case req.RPCID == "maseQ":
		if len(payload) > 0 {
			if arr, ok := sliceAt(payload, 0); ok {
				if id, ok := ValidID(sliceGet(arr, 0)); ok {
					return FlowRPCValue{MediaID: &id}, nil
				}
			}
		}
	case req.RPCID == "jHPbke":
		if pid, ok := sliceGet(payload, 0).(string); ok && uuidPattern.MatchString(pid) {
			val := FlowRPCValue{ProjectID: pid}
			if arr, ok := sliceAt(payload, 1); ok {
				if title, ok := sliceGet(arr, 0).(string); ok {
					if len(title) > 160 {
						title = title[:160]
					}
					val.ProjectTitle = title
				}
			}
			return val, nil
		}
	case req.RPCID == "eb1hJf" || req.RPCID == "jwpduf":
		if gen := matchingGeneration(records, req); gen != nil {
			opID, _ := ValidID(sliceGet(gen, 0))
			mID, _ := ValidID(sliceGet(gen, 2))
			val := extractComplaint(gen)
			val.OperationID = opID
			if mID != "" {
				val.MediaID = &mID
			}
			if req.RPCID == "jwpduf" {
				if clipURL := readyClipURL(gen); clipURL != "" {
					val.VideoURL = clipURL
				}
			}
			return val, nil
		}
		if legacy, ok := sliceAt(payload, 2); ok {
			if sub, ok := sliceGet(legacy, 0).([]any); ok {
				if legID, ok := ValidID(sliceGet(sub, 0)); ok && (req.OperationID == "" || SameID(legID, req.OperationID)) {
					if meta, ok := sliceGet(sub, 3).([]any); ok {
						if metaID, ok := ValidID(sliceGet(meta, 4)); ok {
							return FlowRPCValue{OperationID: metaID, MediaID: &legID}, nil
						}
					}
					val := extractComplaint(sub)
					val.OperationID = legID
					return val, nil
				}
			}
		}
	}
	return FlowRPCValue{}, NewExecutionError("flow_response_invalid", "Resposta do Flow incompatível com o adaptador.", false, false)
}

func collectArrays(root []any) [][]any {
	queue := [][]any{root}
	records := make([][]any, 0, 32)
	for len(queue) > 0 {
		node := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		records = append(records, node)
		for _, child := range node {
			if sub, ok := child.([]any); ok {
				queue = append(queue, sub)
			}
		}
	}
	return records
}

func sliceGet(arr []any, idx int) any {
	if idx < 0 || idx >= len(arr) {
		return nil
	}
	return arr[idx]
}

func sliceAt(arr []any, idx int) ([]any, bool) {
	sub, ok := sliceGet(arr, idx).([]any)
	return sub, ok
}

func intValue(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		i := int(n)
		return i, float64(i) == n
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		i, err := strconv.Atoi(n.String())
		return i, err == nil
	default:
		return 0, false
	}
}

func extractComplaint(record []any) FlowRPCValue {
	var out FlowRPCValue
	if marker, ok := sliceGet(record, 3).(string); ok && len(marker) <= 80 && idPattern.MatchString(marker) {
		out.Status = marker
	}
	detail, ok := sliceAt(record, 5)
	if !ok {
		return out
	}
	block, ok := sliceAt(detail, 8)
	if !ok {
		return out
	}
	code, ok := intValue(sliceGet(block, 0))
	if ok && code >= 0 && code <= 999 {
		out.OutcomeCode = &code
		if code == 4 {
			rawBlock, _ := json.Marshal(block)
			text := string(rawBlock)
			switch {
			case strings.Contains(text, "PUBLIC_ERROR_UNSAFE_GENERATION"):
				out.Complaint = "unsafe_generation"
			case strings.Contains(text, "Media not found."):
				out.Complaint = "media_not_found"
			default:
				out.Complaint = "other"
			}
		}
	}
	return out
}

func isGeneration(record []any, projectID string) bool {
	_, ok0 := ValidID(sliceGet(record, 0))
	_, ok2 := ValidID(sliceGet(record, 2))
	_, ok5 := sliceAt(record, 5)
	return ok0 && SameID(sliceGet(record, 1), projectID) && ok2 && ok5
}

func isVideoRecord(record []any) bool {
	arr7, ok := sliceAt(record, 7)
	if !ok {
		return false
	}
	_, ok0 := sliceAt(arr7, 0)
	return ok0
}

func videoArm(record []any) ([]any, bool) {
	arr7, ok := sliceAt(record, 7)
	if !ok {
		return nil, false
	}
	return sliceAt(arr7, 0)
}

func readyClipURL(record []any) string {
	arm, ok := videoArm(record)
	if !ok {
		return ""
	}
	return CDNURL(sliceGet(arm, 8), "video")
}

func matchingGeneration(records [][]any, req FlowRPCRequest) []any {
	target := req.OperationID
	if target == "" {
		target = req.MediaID
	}
	for _, r := range records {
		if !isGeneration(r, req.ProjectID) {
			continue
		}
		if req.RPCID == "eb1hJf" && !isVideoRecord(r) {
			continue
		}
		if target == "" || SameID(sliceGet(r, 0), target) || SameID(sliceGet(r, 2), target) {
			return r
		}
	}
	return nil
}
