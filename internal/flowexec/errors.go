package flowexec

import (
	"errors"
	"time"
)

const (
	// ActionTimeout limits standard UI interactions in Google Flow.
	ActionTimeout = 30 * time.Second
	// ControlReadyTimeout limits waiting for settings controls or project home readiness.
	ControlReadyTimeout = 15 * time.Second
	// UploadTimeout limits upload initiation and response.
	UploadTimeout = 60 * time.Second
	// ResponseTimeout limits single RPC/response waits.
	ResponseTimeout = 180 * time.Second
	// VideoTimeout limits full video generation completion polling (15 minutes).
	VideoTimeout = 15 * time.Minute
	// StageSettle enforces the 10-second pause between upload/attach/video stages.
	StageSettle = 10 * time.Second
	// ImageConfirmTimeout limits polling for a newly generated or uploaded image.
	ImageConfirmTimeout = 240 * time.Second
	// ImageReuseTimeout limits confirming an existing reused image.
	ImageReuseTimeout = 30 * time.Second
)

// ExecutionError represents a structured failure or uncertainty during Flow execution.
type ExecutionError struct {
	Code             string `json:"code"`
	Message          string `json:"message"`
	NotSubmitted     bool   `json:"notSubmitted"`
	ConfirmedFailure bool   `json:"confirmedFailure"`
}

func (e *ExecutionError) Error() string {
	return e.Message
}

// NewExecutionError builds a structured ExecutionError with explicit submission/confirmation flags.
func NewExecutionError(code, message string, notSubmitted, confirmedFailure bool) error {
	return &ExecutionError{
		Code:             code,
		Message:          message,
		NotSubmitted:     notSubmitted,
		ConfirmedFailure: confirmedFailure,
	}
}

// AsExecutionError unwraps err into *ExecutionError when present.
func AsExecutionError(err error) (*ExecutionError, bool) {
	var ee *ExecutionError
	if errors.As(err, &ee) {
		return ee, true
	}
	return nil, false
}
