package apperror

import (
	"errors"
	"net/http"
)

type Error struct {
	HTTPStatus int
	Code       int
	Message    string
}

func (e *Error) Error() string {
	return e.Message
}

func New(httpStatus int, code int, message string) *Error {
	return &Error{
		HTTPStatus: httpStatus,
		Code:       code,
		Message:    message,
	}
}

func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, 40000, message)
}

func Unauthorized(message string) *Error {
	return New(http.StatusUnauthorized, 40100, message)
}

func Forbidden(message string) *Error {
	return New(http.StatusForbidden, 40300, message)
}

func NotFound(message string) *Error {
	return New(http.StatusNotFound, 40400, message)
}

func Conflict(message string) *Error {
	return New(http.StatusConflict, 40900, message)
}

func Internal(message string) *Error {
	return New(http.StatusInternalServerError, 50000, message)
}

func ServiceUnavailable(message string) *Error {
	return New(http.StatusServiceUnavailable, 50300, message)
}

func From(err error) (*Error, bool) {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
