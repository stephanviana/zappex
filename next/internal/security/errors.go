package security

import "errors"

// CodeManagementSessionRequired marks expired or missing management cookies.
const CodeManagementSessionRequired = "MANAGEMENT_SESSION_REQUIRED"

// CodedError represents an HTTP error with status code and optional machine code.
type CodedError struct {
	Status  int
	Message string
	Code    string
}

// Error returns the human-readable error message.
func (e *CodedError) Error() string {
	return e.Message
}

// BadRequest builds an HTTP 400 CodedError.
func BadRequest(message string) error {
	return &CodedError{Status: 400, Message: message}
}

// Unauthorized builds an HTTP 401 CodedError.
func Unauthorized(message string) error {
	return &CodedError{Status: 401, Message: message}
}

// Forbidden builds an HTTP 403 CodedError.
func Forbidden(message string) error {
	return &CodedError{Status: 403, Message: message}
}

// NotFound builds an HTTP 404 CodedError.
func NotFound(message string) error {
	return &CodedError{Status: 404, Message: message}
}

// Conflict builds an HTTP 409 CodedError.
func Conflict(message string) error {
	return &CodedError{Status: 409, Message: message}
}

// TooManyRequests builds an HTTP 429 CodedError.
func TooManyRequests(message string) error {
	return &CodedError{Status: 429, Message: message}
}

// SessionRequired builds a 401 CodedError carrying MANAGEMENT_SESSION_REQUIRED.
func SessionRequired(message string) error {
	return &CodedError{
		Status:  401,
		Message: message,
		Code:    CodeManagementSessionRequired,
	}
}

// AsCodedError extracts a CodedError from an error chain.
func AsCodedError(err error) (*CodedError, bool) {
	var coded *CodedError
	if errors.As(err, &coded) {
		return coded, true
	}
	return nil, false
}
