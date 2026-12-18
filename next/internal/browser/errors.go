package browser

import (
	"errors"
	"fmt"
)

// BrowserError carries a structured machine-readable error code for Flow browser operations.
type BrowserError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *BrowserError) Error() string {
	return e.Message
}

// Errorf builds a BrowserError with a structured code and formatted message.
func Errorf(code, format string, args ...any) error {
	return &BrowserError{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	}
}

// IsCode reports whether err is a *BrowserError with the given code.
func IsCode(err error, code string) bool {
	var be *BrowserError
	return errors.As(err, &be) && be.Code == code
}

// CodeOf extracts the BrowserError code if err carries one, else fallback.
func CodeOf(err error, fallback string) string {
	var be *BrowserError
	if errors.As(err, &be) && be.Code != "" {
		return be.Code
	}
	return fallback
}
