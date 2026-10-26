// Package httpx provides small, shared HTTP primitives for all API features.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

// Envelope is the stable JSON response shape shared by the Go API.
type Envelope struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// JSON writes an API response in the shared envelope format.
func JSON(w http.ResponseWriter, status int, success bool, message string, data any) {
	if w == nil {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// Response data is controlled by the application. If a value cannot be
	// marshaled, the status has already been sent, so there is no safe way to
	// change it; the encoder error is intentionally ignored here.
	_ = json.NewEncoder(w).Encode(Envelope{Success: success, Message: message, Data: data})
}

// WriteJSON writes an arbitrary JSON value with the same response headers as
// JSON. It is useful for compatibility endpoints whose legacy response shape
// predates the shared Envelope contract.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	if w == nil {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// DecodeJSON decodes exactly one JSON value into dst. It handles the common
// client errors itself, writing a 400 response for malformed input, a 413 for
// an oversized body, and a 415 for a non-JSON Content-Type. The returned error
// lets a handler stop processing after the response has been written.
//
// A non-positive maxBytes uses a conservative 1 MiB limit. Callers handling
// larger payloads should pass their configured limit explicitly.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r == nil {
		return decodeError(w, http.StatusBadRequest, "invalid request", errors.New("request is nil"))
	}
	if dst == nil {
		return decodeError(w, http.StatusBadRequest, "invalid JSON destination", errors.New("destination is nil"))
	}
	if contentType := strings.TrimSpace(r.Header.Get("Content-Type")); contentType != "" {
		mediaType, _, err := mime.ParseMediaType(contentType)
		if err != nil || !strings.EqualFold(mediaType, "application/json") {
			return decodeError(w, http.StatusUnsupportedMediaType, "content type must be application/json", fmt.Errorf("unsupported content type %q", contentType))
		}
	}
	if maxBytes <= 0 {
		maxBytes = 1 << 20
	}
	if r.Body == nil {
		return decodeError(w, http.StatusBadRequest, "invalid JSON body", io.EOF)
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		status := http.StatusBadRequest
		message := "invalid JSON body"
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
			message = "request body is too large"
		}
		return decodeError(w, status, message, err)
	}
	// A second value, including a second JSON object, is never valid for an
	// endpoint request body. Decode it to distinguish clean EOF from trailing
	// data without reading unboundedly.
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		status := http.StatusBadRequest
		message := "invalid JSON body"
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			status = http.StatusRequestEntityTooLarge
			message = "request body is too large"
		}
		if err == nil {
			err = errors.New("request body contains more than one JSON value")
		}
		return decodeError(w, status, message, err)
	}
	return nil
}

func decodeError(w http.ResponseWriter, status int, message string, err error) error {
	JSON(w, status, false, message, nil)
	return err
}

// MethodHandler rejects all methods except the requested method with a JSON
// 405 response and a standards-compliant Allow header.
func MethodHandler(method string, next http.Handler) http.Handler {
	return Methods(method)(next)
}

// Method is a short alias for MethodHandler. It accepts both an http.Handler
// and a plain net/http handler function, which keeps route registration terse
// in feature packages while retaining the shared method guard.
func Method(method string, next any) http.Handler {
	return Methods(method)(asHandler(next))
}

func asHandler(value any) http.Handler {
	switch handler := value.(type) {
	case http.Handler:
		return handler
	case func(http.ResponseWriter, *http.Request):
		return http.HandlerFunc(handler)
	default:
		return nil
	}
}

// Methods returns middleware that permits any of the supplied HTTP methods.
func Methods(allowed ...string) func(http.Handler) http.Handler {
	methods := normalizeMethods(allowed)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !RequireMethod(w, r, methods...) {
				return
			}
			if next == nil {
				JSON(w, http.StatusNotFound, false, "handler is not configured", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireMethod verifies a request method and writes a 405 response when it
// is not in allowed. It returns true when a handler may continue.
func RequireMethod(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	methods := normalizeMethods(allowed)
	if r != nil {
		for _, method := range methods {
			if r.Method == method {
				return true
			}
		}
	}
	if len(methods) > 0 {
		w.Header().Set("Allow", strings.Join(methods, ", "))
	}
	JSON(w, http.StatusMethodNotAllowed, false, "method not allowed", nil)
	return false
}

func normalizeMethods(allowed []string) []string {
	methods := make([]string, 0, len(allowed))
	seen := make(map[string]struct{}, len(allowed))
	for _, method := range allowed {
		method = strings.ToUpper(strings.TrimSpace(method))
		if method == "" {
			continue
		}
		if _, ok := seen[method]; ok {
			continue
		}
		seen[method] = struct{}{}
		methods = append(methods, method)
	}
	return methods
}
