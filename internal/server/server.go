// Package server is the HTTP API, and serves the front end.
package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/Ranieeery/comanda/internal/passkey"
	"github.com/Ranieeery/comanda/internal/push"
	"github.com/Ranieeery/comanda/internal/store"
)

type Options struct {
	Secure     bool // the browser reaches the app over HTTPS
	LocalLogin bool // see config.Config
	PublicURL  *url.URL
	Google     *GoogleLogin
	Proxy      *Proxy // nil when people reach the service directly
	Site       fs.FS
	Push       push.Sender
}

type server struct {
	db            *store.Store
	secure        bool
	google, local bool            // which logins are on
	access        map[string]bool // who the list of emails lets in
	logins        loginLimit
	push          push.Sender
	site          passkey.Site
}

func New(db *store.Store, opts Options) http.Handler {
	s := &server{db: db, secure: opts.Secure, google: opts.Google != nil, local: opts.LocalLogin, push: opts.Push}
	if opts.PublicURL != nil {
		s.site = passkey.Site{Origin: opts.PublicURL.Scheme + "://" + opts.PublicURL.Host, Host: opts.PublicURL.Hostname()}
	}
	mux := http.NewServeMux()
	// Cloud Run reserves some paths that end in z, so /healthz is avoided.
	mux.HandleFunc("GET /ready", s.ready)

	mux.HandleFunc("GET /api/auth/methods", s.methods)
	if opts.Google != nil {
		s.googleRoutes(mux, *opts.Google)
	}
	mux.HandleFunc("GET /api/me", s.evenLocked(s.me))
	mux.HandleFunc("POST /api/auth/logout", s.signedIn(s.logout))
	s.controlRoutes(mux)
	s.lockRoutes(mux)
	s.ledgerRoutes(mux)
	s.importRoutes(mux)
	s.budgetRoutes(mux)
	s.goalRoutes(mux)
	s.peopleRoutes(mux)
	s.linkRoutes(mux)
	s.pushRoutes(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		problem(w, http.StatusNotFound, "no such operation")
	})
	mux.HandleFunc("/", site(opts.Site))

	// Refuses state changes started by other sites, on top of the SameSite cookie.
	sameOrigin := http.NewCrossOriginProtection()
	sameOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		problem(w, http.StatusForbidden, "requests from other sites are not allowed")
	}))
	h := sameOrigin.Handler(mux)
	if opts.LocalLogin {
		mux.HandleFunc("POST /api/auth/local", s.localLogin)
		h = localOnly(h)
	}
	if opts.Proxy != nil {
		h = onlyThrough(*opts.Proxy, h)
	}
	outer := http.NewServeMux() // the platform checks the health without going through the proxy
	outer.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	outer.Handle("/", h)
	return logged(headers(recovered(limited(outer))))
}

func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.db.Ping(r.Context()); err != nil {
		slog.ErrorContext(r.Context(), "database is unreachable", "error", err)
		problem(w, http.StatusServiceUnavailable, "database is unreachable")
		return
	}
	w.WriteHeader(http.StatusOK)
}
