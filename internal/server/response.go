package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Batu-Alp/Notewise/internal/export"
	"github.com/Batu-Alp/Notewise/internal/jobs"
	"github.com/Batu-Alp/Notewise/internal/store"
)

// apiError is an error with an answer for the client. All other errors are
// logged and answered with a general message.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.message }

func errInvalid(message string) error {
	return &apiError{http.StatusBadRequest, "invalid_request", message}
}

func errForbidden(message string) error {
	return &apiError{http.StatusForbidden, "forbidden", message}
}

func errNotFound(message string) error {
	return &apiError{http.StatusNotFound, "not_found", message}
}

func errTooLarge(message string) error {
	return &apiError{http.StatusRequestEntityTooLarge, "too_large", message}
}

func errMediaType(want string) error {
	return &apiError{http.StatusUnsupportedMediaType, "unsupported_media_type", "the Content-Type must be " + want}
}

// asAPIError translates the errors of the store and the job queue.
func asAPIError(err error) (*apiError, bool) {
	if e, ok := errors.AsType[*apiError](err); ok {
		return e, true
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "this job or note does not exist"}, true
	case errors.Is(err, store.ErrDuplicate):
		return &apiError{http.StatusConflict, "duplicate", store.ErrDuplicate.Error()}, true
	case errors.Is(err, store.ErrState):
		return &apiError{http.StatusConflict, "invalid_state", store.ErrState.Error()}, true
	case errors.Is(err, jobs.ErrUploadMissing):
		return &apiError{http.StatusConflict, "invalid_state", jobs.ErrUploadMissing.Error()}, true
	case errors.Is(err, export.ErrUnavailable):
		return &apiError{http.StatusConflict, "export_unavailable", err.Error()}, true
	}
	return nil, false
}

// handlerFunc is a handler that returns an error instead of writing it.
type handlerFunc func(w http.ResponseWriter, r *http.Request) error

func (s *server) handle(h handlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	})
}

func (s *server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	e, ok := asAPIError(err)
	if !ok {
		s.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		e = &apiError{http.StatusInternalServerError, "internal", "something went wrong: see the server log"}
	}
	type body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	writeJSON(w, e.status, map[string]body{"error": {e.code, e.message}})
}

// writeJSON cannot report an error: the values always encode, and a failed
// write means that the client is gone.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
