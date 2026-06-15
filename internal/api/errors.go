package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/nickpearson/talos-ui/internal/auth"
	"github.com/nickpearson/talos-ui/internal/talos"
)

// apiError is the JSON error envelope.
type apiError struct {
	Error errBody `json:"error"`
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, httpCode int, code, msg string) {
	writeJSON(w, httpCode, apiError{Error: errBody{Code: code, Message: msg}})
}

// httpStatusOf maps an error to an HTTP status and machine-readable code.
func httpStatusOf(err error) (int, string) {
	switch {
	case errors.Is(err, talos.ErrNotConfigured):
		return http.StatusPreconditionFailed, "not_configured"
	case errors.Is(err, auth.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "timeout"
	case errors.Is(err, context.Canceled):
		return 499, "canceled"
	}
	if st, ok := status.FromError(err); ok && st.Code() != codes.OK && st.Code() != codes.Unknown {
		switch st.Code() {
		case codes.InvalidArgument, codes.FailedPrecondition, codes.OutOfRange:
			return http.StatusBadRequest, "invalid_argument"
		case codes.NotFound:
			return http.StatusNotFound, "not_found"
		case codes.AlreadyExists, codes.Aborted:
			return http.StatusConflict, "conflict"
		case codes.PermissionDenied:
			return http.StatusForbidden, "permission_denied"
		case codes.Unauthenticated:
			return http.StatusUnauthorized, "unauthenticated"
		case codes.ResourceExhausted:
			return http.StatusTooManyRequests, "resource_exhausted"
		case codes.Unimplemented:
			return http.StatusNotImplemented, "unimplemented"
		case codes.Unavailable:
			return http.StatusBadGateway, "talos_unavailable"
		case codes.DeadlineExceeded:
			return http.StatusGatewayTimeout, "timeout"
		}
	}
	return http.StatusInternalServerError, "internal"
}

// fail writes the mapped error response and logs server-side failures.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	code, kind := httpStatusOf(err)
	if code >= 500 {
		s.log.Error("request failed", slog.String("path", r.URL.Path), slog.Any("err", err))
	}
	writeErr(w, code, kind, err.Error())
}

// decodeJSON parses a bounded JSON request body into T.
func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var v T
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body: "+err.Error())
		return v, false
	}
	return v, true
}

// requireConfirm enforces the confirm:true contract on destructive actions.
func requireConfirm(w http.ResponseWriter, confirmed bool) bool {
	if !confirmed {
		writeErr(w, http.StatusBadRequest, "confirm_required",
			`this action is destructive: repeat the request with "confirm": true`)
		return false
	}
	return true
}
