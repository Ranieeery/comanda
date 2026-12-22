// Package server is the HTTP API.
package server

import (
	"log/slog"
	"net/http"

	"github.com/Ranieeery/comanda/internal/store"
)

type server struct{ db *store.Store }

func New(db *store.Store) http.Handler {
	s := &server{db: db}
	mux := http.NewServeMux()
	// Cloud Run reserves some paths that end in z, so /healthz is avoided.
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /ready", s.ready)
	return logged(headers(recovered(limited(mux))))
}

func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		slog.ErrorContext(r.Context(), "database is unreachable", "error", err)
		problem(w, http.StatusServiceUnavailable, "database is unreachable")
		return
	}
	w.WriteHeader(http.StatusOK)
}
