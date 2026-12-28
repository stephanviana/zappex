package queue

import (
	"flashflow/internal/batches"
)

const (
	// FlowDownloadIntervalMs enforces the 45-second interval after each confirmed MP4 download.
	FlowDownloadIntervalMs int64 = 45_000
	// TaskExecutionTimeoutMs matches the 15-minute maximum active take attempt window.
	TaskExecutionTimeoutMs int64 = 15 * 60 * 1000
	// AutoRetryWindowMs matches the 24-hour pre-send retry window.
	AutoRetryWindowMs int64 = 24 * 60 * 60 * 1000
)

// FlowReference matches flowReferenceSchema for approved browser materials.
type FlowReference struct {
	AssetID string `json:"assetId"`
	Name    string `json:"name"`
	MIME    string `json:"mime"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

// FlowApproval records image and video generation budget for one take.
type FlowApproval struct {
	ApprovedAt       int64 `json:"approvedAt"`
	ImageGenerations int   `json:"imageGenerations"`
	VideoGenerations int   `json:"videoGenerations"`
}

// FlowSettings matches flowSettingsSchema stored in queue_tasks.input.
type FlowSettings struct {
	BatchID            string        `json:"batchId,omitempty"`
	ProjectID          string        `json:"projectId"`
	ImageModel         string        `json:"imageModel"`
	VideoModel         string        `json:"videoModel"`
	Aspect             string        `json:"aspect"`
	Seed               *int64        `json:"seed"`
	Driver             string        `json:"driver,omitempty"`
	MaxVideoCredits    int           `json:"maxVideoCredits,omitempty"`
	Reference          FlowReference `json:"reference"`
	ImageSourceTaskKey string        `json:"imageSourceTaskKey,omitempty"`
	Output             *FlowOutput   `json:"output,omitempty"`
	Approval           FlowApproval  `json:"approval"`
}

// FlowOutput describes the relative target video folder and filename.
type FlowOutput struct {
	Root      string `json:"root"`
	Directory string `json:"directory"`
	Filename  string `json:"filename"`
}

// TaskInput matches taskInputSchema for google-flow queue tasks.
type TaskInput struct {
	TaskKey     string                  `json:"taskKey"`
	Product     string                  `json:"product"`
	Video       string                  `json:"video"`
	Format      string                  `json:"format"`
	Take        string                  `json:"take"`
	References  []any                   `json:"references"`
	Original    batches.OriginalPrompts `json:"original"`
	Executor    string                  `json:"executor"`
	MaxAttempts int                     `json:"maxAttempts"`
	Flow        *FlowSettings           `json:"flow,omitempty"`
}

// SourceImage identifies an already generated Flow media asset.
type SourceImage struct {
	TaskID  string `json:"taskId"`
	MediaID string `json:"mediaId"`
}

// FlowExecuteMessage matches flowExecuteSchema sent to flow-mcp over WebSocket.
type FlowExecuteMessage struct {
	Type          string                  `json:"type"`
	TaskID        string                  `json:"taskId"`
	AttemptID     string                  `json:"attemptId"`
	AttemptNumber int                     `json:"attemptNumber"`
	Flow          FlowSettings            `json:"flow"`
	Original      batches.OriginalPrompts `json:"original"`
	SourceImage   *SourceImage            `json:"sourceImage,omitempty"`
}

// QueueError matches queueErrorSchema reported in failed or uncertain states.
type QueueError struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	Retryable    bool   `json:"retryable"`
	NotSubmitted bool   `json:"notSubmitted"`
}

// QueueResult matches completed media metadata and file path returned by Chrome.
type QueueResult struct {
	ImageMediaID string `json:"imageMediaId,omitempty"`
	VideoMediaID string `json:"videoMediaId,omitempty"`
	OperationID  string `json:"operationId,omitempty"`
	DownloadID   any    `json:"downloadId,omitempty"`
	FilePath     string `json:"filePath,omitempty"`
	RelativePath string `json:"relativePath,omitempty"`
	FileSize     int64  `json:"fileSize,omitempty"`
	CompletedAt  int64  `json:"completedAt,omitempty"`
}

// QueueProgressMessage matches queueProgressSchema received from flow-mcp.
type QueueProgressMessage struct {
	Type         string       `json:"type"`
	TaskID       string       `json:"taskId"`
	AttemptID    string       `json:"attemptId"`
	State        string       `json:"state"`
	GenerationID string       `json:"generationId,omitempty"`
	Result       *QueueResult `json:"result,omitempty"`
	Error        *QueueError  `json:"error,omitempty"`
}

// QueueCheckpointMessage matches queueCheckpointSchema received from flow-mcp.
type QueueCheckpointMessage struct {
	Type         string `json:"type"`
	TaskID       string `json:"taskId"`
	AttemptID    string `json:"attemptId"`
	Stage        string `json:"stage"`
	MediaID      string `json:"mediaId,omitempty"`
	SourceTaskID string `json:"sourceTaskId,omitempty"`
	OperationID  string `json:"operationId,omitempty"`
	DownloadID   any    `json:"downloadId,omitempty"`
}

// TaskSummary matches taskSummarySchema returned in GET /api/queue.
type TaskSummary struct {
	Review        *UncertainReview `json:"review,omitempty"`
	BatchID       *string          `json:"batchId,omitempty"`
	BatchName     *string          `json:"batchName,omitempty"`
	ID            string           `json:"id"`
	TaskKey       string           `json:"taskKey"`
	Executor      string           `json:"executor"`
	Step          *string          `json:"step"`
	Product       string           `json:"product"`
	Video         string           `json:"video"`
	Format        string           `json:"format"`
	Take          string           `json:"take"`
	State         string           `json:"state"`
	AttemptCount  int              `json:"attemptCount"`
	MaxAttempts   int              `json:"maxAttempts"`
	Revision      int              `json:"revision"`
	CreatedAt     int64            `json:"createdAt"`
	UpdatedAt     int64            `json:"updatedAt"`
	NextAttemptAt int64            `json:"nextAttemptAt"`
	GenerationID  *string          `json:"generationId"`
	SafeToRetry   bool             `json:"safeToRetry"`
	Result        *QueueResult     `json:"result"`
	LastError     *QueueError      `json:"lastError"`
}

// QueueSnapshot matches queueSnapshotSchema expected by flow-mcp and UI.
type QueueSnapshot struct {
	ProjectReviews  []ProjectReview `json:"projectReviews,omitempty"`
	Running         bool            `json:"running"`
	OperatorPaused  bool            `json:"operatorPaused,omitempty"`
	BlockedByReview bool            `json:"blockedByReview"`
	Tasks           []TaskSummary   `json:"tasks"`
	Counts          map[string]int  `json:"counts"`
}

// TaskRecord mirrors a full queue_tasks database row.
type TaskRecord struct {
	Sequence        int64
	ID              string
	ClientID        string
	TaskKey         string
	BatchID         string
	InputRaw        string
	InputHash       string
	Input           TaskInput
	State           string
	AttemptCount    int
	MaxAttempts     int
	Revision        int
	CreatedAt       int64
	UpdatedAt       int64
	NextAttemptAt   int64
	ActiveAttemptID string
	ConnectionID    string
	DeadlineAt      int64
	GenerationID    string
	ResultRaw       string
	Result          *QueueResult
	LastErrorRaw    string
	LastError       *QueueError
	SafeToRetry     bool
}

// TaskCheckpoint mirrors a row from queue_checkpoints.
type TaskCheckpoint struct {
	Sequence  int64  `json:"sequence"`
	TaskID    string `json:"taskId"`
	AttemptID string `json:"attemptId"`
	Stage     string `json:"stage"`
	At        int64  `json:"at"`
	Payload   string `json:"payload"`
}

// TaskEvent mirrors a row from queue_events.
type TaskEvent struct {
	Sequence  int64  `json:"sequence"`
	TaskID    string `json:"taskId"`
	State     string `json:"state"`
	At        int64  `json:"at"`
	AttemptID string `json:"attemptId,omitempty"`
	Reason    string `json:"reason"`
	Error     string `json:"error,omitempty"`
}

// TaskAttempt mirrors a row from queue_attempts.
type TaskAttempt struct {
	Input        *TaskInput `json:"input,omitempty"`
	InputHash    string     `json:"inputHash,omitempty"`
	ID           string     `json:"id"`
	TaskID       string     `json:"taskId"`
	Number       int        `json:"number"`
	ConnectionID string     `json:"connectionId"`
	StartedAt    int64      `json:"startedAt"`
	FinishedAt   *int64     `json:"finishedAt"`
	State        string     `json:"state"`
	GenerationID string     `json:"generationId,omitempty"`
	Error        string     `json:"error,omitempty"`
}

// DownloadRecoveryCommand matches downloadRecoveryCommandSchema for flow-browser recovery.
type DownloadRecoveryCommand struct {
	RecoveryID   string      `json:"recoveryId"`
	TaskID       string      `json:"taskId"`
	AttemptID    string      `json:"attemptId"`
	ProjectID    string      `json:"projectId"`
	ImageMediaID string      `json:"imageMediaId"`
	OperationID  string      `json:"operationId"`
	VideoMediaID string      `json:"videoMediaId,omitempty"`
	Output       *FlowOutput `json:"output,omitempty"`
}

// DownloadRecoveryApproval represents authorization payload from operator/agent.
type DownloadRecoveryApproval struct {
	RequestID        string `json:"requestId"`
	ExpectedRevision int    `json:"expectedRevision"`
	UserAuthorized   bool   `json:"userAuthorized"`
}

// DownloadRecoveryAction represents progress updates sent by flow-mcp during recovery.
type DownloadRecoveryAction struct {
	RecoveryID string       `json:"recoveryId"`
	Action     string       `json:"action"`
	MediaID    string       `json:"mediaId,omitempty"`
	DownloadID string       `json:"downloadId,omitempty"`
	Result     *QueueResult `json:"result,omitempty"`
	Code       string       `json:"code,omitempty"`
}

// DownloadRecoveryRecord represents the persisted state of a recovery attempt.
type DownloadRecoveryRecord struct {
	ID           string                  `json:"id"`
	ClientID     string                  `json:"clientId"`
	TaskID       string                  `json:"taskId"`
	AttemptID    string                  `json:"attemptId"`
	TaskRevision int                     `json:"taskRevision"`
	State        string                  `json:"state"`
	AuthorizedAt int64                   `json:"authorizedAt"`
	ClaimedAt    *int64                  `json:"claimedAt"`
	FinishedAt   *int64                  `json:"finishedAt"`
	VideoMediaID string                  `json:"videoMediaId,omitempty"`
	DownloadID   string                  `json:"downloadId,omitempty"`
	ErrorCode    string                  `json:"errorCode,omitempty"`
	Command      DownloadRecoveryCommand `json:"command"`
	Result       *QueueResult            `json:"result,omitempty"`
}

// QueueActionRequest represents retry/cancel/resolve requests from operator or diagnostics.
type QueueActionRequest struct {
	Action                   string `json:"action"`
	RequestID                string `json:"requestId"`
	TaskID                   string `json:"taskId"`
	ExpectedRevision         int    `json:"expectedRevision"`
	ConfirmedFailure         bool   `json:"confirmedFailure,omitempty"`
	Approve                  bool   `json:"approve,omitempty"`
	StartQueue               bool   `json:"startQueue,omitempty"`
	Outcome                  string `json:"outcome,omitempty"`
	Note                     string `json:"note,omitempty"`
	ExpectedImageGenerations *int   `json:"expectedImageGenerations,omitempty"`
}
