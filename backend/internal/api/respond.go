// respond.go

package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// apiError is an error
type apiError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
	cause   error // what led to it, for errors.As; never sent
}

func (e *apiError) Error() string {
	return e.Code + ": " + e.Message
}

func (e *apiError) Unwrap() error { return e.cause }

func unauthorized() *apiError {
	return &apiError{
		Status:  http.StatusUnauthorized,
		Code:    "unauthorized",
		Message: "Authentication is required",
	}
}
func locked() *apiError {
	return &apiError{
		Status:  http.StatusLocked,
		Code:    "locked",
		Message: "FistBump is locked. Enter your password to continue.",
	}
}

func badRequest(msg string) *apiError {
	return &apiError{
		Status:  http.StatusBadRequest,
		Code:    "bad_request",
		Message: msg,
	}
}

func notFound(msg string) *apiError {
	return &apiError{
		Status:  http.StatusNotFound,
		Code:    "not_found",
		Message: msg,
	}
}

func validationFailed(msg string) *apiError {
	return &apiError{
		Status:  http.StatusUnprocessableEntity,
		Code:    "validation_failed",
		Message: msg,
	}
}

// validationError is a 422 that names the JSON field at fault, so the form can mark it.
func validationError(field, msg string) *apiError {
	e := validationFailed(msg)
	e.Details = map[string]any{"field": field}
	return e
}

func conflict(msg string) *apiError {
	return &apiError{
		Status:  http.StatusConflict,
		Code:    "conflict",
		Message: msg,
	}
}

func notImplemented() *apiError {
	return &apiError{
		Status:  http.StatusNotImplemented,
		Code:    "not_implemented",
		Message: "This feature is not yet available",
	}
}

// unavailable is a 503 for an AI engine that was asked for but cannot run.
func unavailable(msg string) *apiError {
	return &apiError{
		Status:  http.StatusServiceUnavailable,
		Code:    "ai_unavailable",
		Message: msg,
	}
}

func upstreamError(msg string) *apiError {
	return &apiError{
		Status:  http.StatusBadGateway,
		Code:    "upstream_error",
		Message: msg,
	}
}

// errorBody is the error shape in docs/api.md.
type errorBody struct {
	Error struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	// set content type
	w.Header().Set("Content-Type", "application/json")

	// write status header
	w.WriteHeader(status)

	// encode; on error log
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The response may already be partially written; log the error
		slog.Error("encode response", "err", err)
	}
}

// internal is the answer to an error with no apiError of its own. The cause is logged, never sent, so
// the message says what the user can do instead.
func internal() *apiError {
	return &apiError{
		Status:  http.StatusInternalServerError,
		Code:    "internal",
		Message: "Something went wrong inside FistBump. Try again, and restart the app if it keeps happening.",
	}
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		slog.Error("unhandled error", "err", err)
		apiErr = internal()
	}

	var body errorBody
	body.Error.Code = apiErr.Code
	body.Error.Message = apiErr.Message
	body.Error.Details = apiErr.Details
	writeJSON(w, apiErr.Status, body)
}

type handlerFunc func(w http.ResponseWriter, r *http.Request) error

// handle adapts h: nil means h wrote the response; *apiError
// picks the response; anything else is a 500
func handle(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			writeError(w, err)
		}
	})
}
