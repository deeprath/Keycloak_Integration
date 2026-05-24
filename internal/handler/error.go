package handler

import "net/http"

type ErrorCode string

const (
	ErrCodeInvalidRequest ErrorCode = "INVALID_REQUEST"
	ErrCodeUnauthorized   ErrorCode = "UNAUTHORIZED"
	ErrCodeForbidden      ErrorCode = "FORBIDDEN"
	ErrCodeNotFound       ErrorCode = "NOT_FOUND"
	ErrCodeConflict       ErrorCode = "CONFLICT"
	ErrCodeValidation     ErrorCode = "VALIDATION_ERROR"
	ErrCodeInternal       ErrorCode = "INTERNAL_ERROR"
	ErrCodeUnavailable    ErrorCode = "SERVICE_UNAVAILABLE"
	ErrCodeRateLimit      ErrorCode = "RATE_LIMIT_EXCEEDED"
)

type APIError struct {
	Code       ErrorCode  `json:"code"`
	Message    string     `json:"message"`
	StatusCode int        `json:"-"`
	Details    ErrorDetails `json:"details,omitempty"`
}

type ErrorDetails struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message,omitempty"`
}

func NewAPIError(code ErrorCode, message string, statusCode int) *APIError {
	return &APIError{
		Code:       code,
		Message:    message,
		StatusCode: statusCode,
	}
}

func NewValidationError(field, message string) *APIError {
	return &APIError{
		Code:       ErrCodeValidation,
		Message:    "Validation failed",
		StatusCode: http.StatusBadRequest,
		Details: ErrorDetails{
			Field:   field,
			Message: message,
		},
	}
}

func BadRequest(message string) *APIError {
	return NewAPIError(ErrCodeInvalidRequest, message, http.StatusBadRequest)
}

func Unauthorized(message string) *APIError {
	return NewAPIError(ErrCodeUnauthorized, message, http.StatusUnauthorized)
}

func Forbidden(message string) *APIError {
	return NewAPIError(ErrCodeForbidden, message, http.StatusForbidden)
}

func NotFound(message string) *APIError {
	return NewAPIError(ErrCodeNotFound, message, http.StatusNotFound)
}

func Conflict(message string) *APIError {
	return NewAPIError(ErrCodeConflict, message, http.StatusConflict)
}

func InternalError(message string) *APIError {
	return NewAPIError(ErrCodeInternal, message, http.StatusInternalServerError)
}

func ServiceUnavailable(message string) *APIError {
	return NewAPIError(ErrCodeUnavailable, message, http.StatusServiceUnavailable)
}

func RateLimitExceeded(message string) *APIError {
	return NewAPIError(ErrCodeRateLimit, message, http.StatusTooManyRequests)
}
