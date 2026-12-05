package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

var errNoRoute = errors.New("no such route")

func (s *Server) public(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			s.writeError(w, r, err)
		}
	}
}

func (s *Server) authed(h func(http.ResponseWriter, *http.Request, domain.User) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := s.d.Auth.Authenticate(r.Context(), bearerToken(r))
		if err == nil {
			err = h(w, r, actor)
		}
		if err != nil {
			s.writeError(w, r, err)
		}
	}
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
		return strings.TrimSpace(h[len(prefix):])
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any, max int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return err
		}
		return gerr.Wrap(gerr.ErrInvalidInput, "malformed JSON body: %v", err)
	}
	return nil
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := classify(err)
	if status >= 500 {
		s.d.Logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err.Error())
	}
	writeJSON(w, status, models.ErrorBody{Error: models.ErrorDetail{Code: code, Message: msg}})
}

// classify maps typed errors to an HTTP status, wire code and a safe message.
func classify(err error) (int, string, string) {
	var mbe *http.MaxBytesError
	switch {
	case errors.Is(err, errNoRoute):
		return http.StatusNotFound, "not_found", "no such route"
	case errors.As(err, &mbe), errors.Is(err, gerr.ErrPayloadTooLarge):
		return http.StatusRequestEntityTooLarge, gerr.Code(gerr.ErrPayloadTooLarge), "payload too large"
	case errors.Is(err, gerr.ErrProjectNotFound), errors.Is(err, gerr.ErrSnapshotNotFound),
		errors.Is(err, gerr.ErrObjectNotFound), errors.Is(err, gerr.ErrPackageNotFound),
		errors.Is(err, gerr.ErrSubmissionNotFound), errors.Is(err, gerr.ErrBumpedNotFound):
		return http.StatusNotFound, gerr.Code(err), err.Error()
	case errors.Is(err, gerr.ErrProjectExists), errors.Is(err, gerr.ErrVersionExists), errors.Is(err, gerr.ErrUserExists),
		errors.Is(err, gerr.ErrSubmissionClosed):
		return http.StatusConflict, gerr.Code(err), err.Error()
	case errors.Is(err, gerr.ErrAuthenticationRequired), errors.Is(err, gerr.ErrInvalidCredentials):
		return http.StatusUnauthorized, gerr.Code(err), err.Error()
	case errors.Is(err, gerr.ErrPermissionDenied):
		return http.StatusForbidden, gerr.Code(err), err.Error()
	case errors.Is(err, gerr.ErrInvalidInput), errors.Is(err, gerr.ErrInvalidManifest),
		errors.Is(err, gerr.ErrIntegrityMismatch), errors.Is(err, gerr.ErrUnsafeArchive):
		return http.StatusBadRequest, gerr.Code(err), err.Error()
	case errors.Is(err, gerr.ErrStorageUnavailable):
		return http.StatusServiceUnavailable, gerr.Code(err), "storage unavailable"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return 499, "canceled", "request canceled"
	}
	return http.StatusInternalServerError, "internal", "internal server error"
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request", "event", "http_request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

func recoverMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Error("panic in handler", "path", r.URL.Path, "panic", rec)
				writeJSON(w, http.StatusInternalServerError, models.ErrorBody{
					Error: models.ErrorDetail{Code: "internal", Message: "internal server error"},
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
