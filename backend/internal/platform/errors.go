package platform

import "errors"

// Domain errors mapped to HTTP status codes by the HTTP adapter.
var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrUnauthorized = errors.New("unauthorized")
	ErrConflict     = errors.New("conflict")
	ErrPrecondition = errors.New("precondition failed")
	ErrInvalid      = errors.New("invalid input")
	ErrLocked       = errors.New("locked")
)

// Error carries a user-facing message and a stable code for the clients.
type Error struct {
	Kind    error
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Kind }

// Invalid builds a validation error.
func Invalid(code, msg string) error { return &Error{Kind: ErrInvalid, Code: code, Message: msg} }

// NotFound builds a not-found error.
func NotFound(msg string) error { return &Error{Kind: ErrNotFound, Code: "not_found", Message: msg} }

// Forbidden builds a permission error.
func Forbidden(msg string) error { return &Error{Kind: ErrForbidden, Code: "forbidden", Message: msg} }
