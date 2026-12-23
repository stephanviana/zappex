package batches

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// BatchDraft declares the immutable creation request for a Flow project batch.
type BatchDraft struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}

// Batch matches batchSchema from the browser executor wire contract.
type Batch struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Mode         string  `json:"mode"`
	Status       string  `json:"status"`
	ProjectID    *string `json:"projectId"`
	ProjectTitle *string `json:"projectTitle"`
	Revision     int     `json:"revision"`
	CreatedAt    int64   `json:"createdAt"`
	UpdatedAt    int64   `json:"updatedAt"`
}

// BatchAction represents prepare/claim/settle/reset requests from flow-mcp.
type BatchAction struct {
	Action           string      `json:"action"`
	Draft            *BatchDraft `json:"draft,omitempty"`
	ID               string      `json:"id,omitempty"`
	ExpectedRevision *int        `json:"expectedRevision,omitempty"`
	AttemptID        string      `json:"attemptId,omitempty"`
	ProjectID        string      `json:"projectId,omitempty"`
	ProjectTitle     string      `json:"projectTitle,omitempty"`
	Outcome          string      `json:"outcome,omitempty"`
}

// BatchReply matches batchActionReplySchema returned by POST /api/batches.
type BatchReply struct {
	Batch     Batch  `json:"batch"`
	AttemptID string `json:"attemptId,omitempty"`
}

// OriginalPrompts matches originalPromptsSchema in protocol.
type OriginalPrompts struct {
	ImagePrompt string `json:"imagePrompt"`
	VideoPrompt string `json:"videoPrompt"`
	Copy        string `json:"copy"`
}

// TakeOutput identifies the Flow folder group and target MP4 filename.
type TakeOutput struct {
	GroupID  string `json:"groupId"`
	Filename string `json:"filename"`
}

// ImportTake matches importTakeSchema in protocol.
type ImportTake struct {
	ID             string          `json:"id"`
	Product        string          `json:"product"`
	Video          string          `json:"video"`
	Take           string          `json:"take"`
	Reference      string          `json:"reference"`
	Original       OriginalPrompts `json:"original"`
	ImageModel     string          `json:"imageModel"`
	VideoModel     string          `json:"videoModel"`
	Aspect         string          `json:"aspect"`
	ReuseImageFrom string          `json:"reuseImageFrom,omitempty"`
	Output         *TakeOutput     `json:"output,omitempty"`
}

// ImportManifest matches importManifestSchema in protocol.
type ImportManifest struct {
	Version int          `json:"version"`
	ID      string       `json:"id"`
	Tasks   []ImportTake `json:"tasks"`
}

// ApprovedReference matches the reference metadata inside DispatchCommand.
type ApprovedReference struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// DispatchAuthorization records explicit user authorization bounds.
type DispatchAuthorization struct {
	ApprovedAt       int64 `json:"approvedAt"`
	ExpiresAt        int64 `json:"expiresAt"`
	ImageGenerations int   `json:"imageGenerations"`
	VideoGenerations int   `json:"videoGenerations"`
}

// DispatchCommand matches dispatchCommandSchema expected by flow-mcp.
type DispatchCommand struct {
	Version       int                   `json:"version"`
	ID            string                `json:"id"`
	ClientID      string                `json:"clientId"`
	Name          string                `json:"name"`
	Source        string                `json:"source"`
	Manifest      ImportManifest        `json:"manifest"`
	References    []ApprovedReference   `json:"references"`
	Authorization DispatchAuthorization `json:"authorization"`
}

// DispatchFailure records structured pre-creation or creation uncertainty details.
type DispatchFailure struct {
	Stage string `json:"stage"`
	Code  string `json:"code"`
	Sent  bool   `json:"sent"`
}

// DispatchRecord matches dispatchRecordSchema returned by GET /api/dispatch.
type DispatchRecord struct {
	Command DispatchCommand `json:"command"`
	State   string          `json:"state"`
	Message string          `json:"message"`
}

// DispatchUpdate matches dispatchUpdateSchema sent by POST /api/dispatch.
type DispatchUpdate struct {
	ID      string           `json:"id"`
	State   string           `json:"state"`
	Message string           `json:"message"`
	Failure *DispatchFailure `json:"failure,omitempty"`
}

// ClosureRecord mirrors rows from dispatch_closures.
type ClosureRecord struct {
	DispatchID      string `json:"dispatchId"`
	ReviewHash      string `json:"reviewHash"`
	PreparationHash string `json:"preparationHash"`
	Note            string `json:"note"`
	ClosedAt        int64  `json:"closedAt"`
}

// StoredDispatch represents the full persisted dispatch_commands row for internal services.
type StoredDispatch struct {
	ID        string           `json:"id"`
	ClientID  string           `json:"clientId"`
	Command   DispatchCommand  `json:"command"`
	Body      string           `json:"body"`
	BodyHash  string           `json:"bodyHash"`
	State     string           `json:"state"`
	Message   string           `json:"message"`
	Failure   *DispatchFailure `json:"failure,omitempty"`
	Closure   *ClosureRecord   `json:"closure,omitempty"`
	CreatedAt int64            `json:"createdAt"`
}

// StableImportID reproduces @flow-batch/protocol stableImportId byte-for-byte.
func StableImportID(parts []string) (string, error) {
	encoded, err := MarshalCompact(parts)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	hexStr := hex.EncodeToString(sum[:])
	return hexStr[:8] + "-" + hexStr[8:12] + "-8" + hexStr[13:16] + "-8" + hexStr[17:20] + "-" + hexStr[20:32], nil
}

// MarshalCompact encodes JSON with HTML escaping disabled for Node JSON.stringify parity.
func MarshalCompact(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// ContentHash computes the lowercase SHA-256 hex digest of compact JSON.
func ContentHash(value any) (string, error) {
	encoded, err := MarshalCompact(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
