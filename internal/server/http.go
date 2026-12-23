package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"runtime/debug"
	"time"
)

// problem answers an error in the RFC 9457 format.
func problem(w http.ResponseWriter, status int, detail string) {
	write(w, status, "application/problem+json", map[string]any{
		"title": http.StatusText(status), "status": status, "detail": detail,
	})
}

func write(w http.ResponseWriter, status int, contentType string, body any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("response was not sent", "error", err)
	}
}

// read decodes the JSON body. When it cannot, it answers the request and returns false.
func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
		problem(w, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	body := json.NewDecoder(r.Body)
	body.DisallowUnknownFields()
	err := body.Decode(into)
	if err == nil {
		if _, extra := body.Token(); extra != io.EOF {
			err = errors.New("more than one JSON value")
		}
	}
	if tooLarge(w, err) {
		return false
	}
	if err != nil { // its text could repeat what the user typed, so it is not sent nor logged
		problem(w, http.StatusBadRequest, "the body is not valid JSON for this operation")
		return false
	}
	return true
}

func tooLarge(w http.ResponseWriter, err error) bool {
	var limit *http.MaxBytesError
	if !errors.As(err, &limit) {
		return false
	}
	problem(w, http.StatusRequestEntityTooLarge, "the request is too large")
	return true
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store") // answers carry financial data
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func recovered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.ErrorContext(r.Context(), "panic", "error", v, "stack", string(debug.Stack()))
				problem(w, http.StatusInternalServerError, "unexpected error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// limited caps the request body. http.MaxBytesHandler does the same on a copy of the request,
// which would hide the route pattern from logged.
func limited(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}

// logged records the route pattern instead of the URL, which could carry personal data.
func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		switch {
		case rec.status >= http.StatusInternalServerError:
			level = slog.LevelError
		case r.Pattern == "GET /ready" || r.Pattern == "GET /health":
			level = slog.LevelDebug // asked every few seconds
		}
		slog.Log(r.Context(), level, "request", "method", r.Method, "route", r.Pattern,
			"status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
