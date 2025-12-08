package errors

import (
	"fmt"
	"net/http"
)

// AppError represents an application error
type AppError struct {
	Code     int    `json:"code"`
	Message  string `json:"message"`
	HTTPCode int    `json:"-"`
	Err      error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

// Unwrap returns the wrapped error
func (e *AppError) Unwrap() error {
	return e.Err
}

// New creates a new AppError
func New(code int, message string) *AppError {
	return &AppError{
		Code:     code,
		Message:  message,
		HTTPCode: http.StatusInternalServerError,
	}
}

// NewWithHTTP creates a new AppError with HTTP status code
func NewWithHTTP(code int, httpCode int, message string) *AppError {
	return &AppError{
		Code:     code,
		Message:  message,
		HTTPCode: httpCode,
	}
}

// Wrap wraps an error with AppError
func Wrap(err error, code int, message string) *AppError {
	return &AppError{
		Code:     code,
		Message:  message,
		HTTPCode: http.StatusInternalServerError,
		Err:      err,
	}
}

// Common error codes
const (
	CodeSuccess           = 0
	CodeUnknown           = 10000
	CodeInvalidParam      = 10001
	CodeUnauthorized      = 10002
	CodeForbidden         = 10003
	CodeNotFound          = 10004
	CodeInternalError     = 10005
	CodeDatabaseError     = 10006
	CodeCacheError        = 10007
	CodeThirdPartyError   = 10008
	CodeRateLimitExceeded = 10009
)

// Predefined errors
var (
	ErrUnknown           = NewWithHTTP(CodeUnknown, http.StatusInternalServerError, "unknown error")
	ErrInvalidParam      = NewWithHTTP(CodeInvalidParam, http.StatusBadRequest, "invalid parameter")
	ErrUnauthorized      = NewWithHTTP(CodeUnauthorized, http.StatusUnauthorized, "unauthorized")
	ErrForbidden         = NewWithHTTP(CodeForbidden, http.StatusForbidden, "forbidden")
	ErrNotFound          = NewWithHTTP(CodeNotFound, http.StatusNotFound, "resource not found")
	ErrInternalError     = NewWithHTTP(CodeInternalError, http.StatusInternalServerError, "internal server error")
	ErrDatabaseError     = NewWithHTTP(CodeDatabaseError, http.StatusInternalServerError, "database error")
	ErrCacheError        = NewWithHTTP(CodeCacheError, http.StatusInternalServerError, "cache error")
	ErrThirdPartyError   = NewWithHTTP(CodeThirdPartyError, http.StatusInternalServerError, "third party service error")
	ErrRateLimitExceeded = NewWithHTTP(CodeRateLimitExceeded, http.StatusTooManyRequests, "rate limit exceeded")
)

// Is checks if the error is an AppError with the given code
func Is(err error, code int) bool {
	if appErr, ok := err.(*AppError); ok {
		return appErr.Code == code
	}
	return false
}
