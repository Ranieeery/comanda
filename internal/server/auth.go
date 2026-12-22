package server

import (
	"errors"
	"log/slog"
	"net"
	"net/http"

	"github.com/Ranieeery/comanda/internal/config"
	"github.com/Ranieeery/comanda/internal/store"
)

type sessionHandler func(http.ResponseWriter, *http.Request, store.Session)

// signedIn only calls next when the request carries a valid session.
func (s *server) signedIn(next sessionHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.cookieName())
		if err != nil {
			problem(w, http.StatusUnauthorized, "sign in first")
			return
		}
		session, err := s.db.Session(r.Context(), cookie.Value)
		if errors.Is(err, store.ErrNoSession) {
			s.setCookie(w, "", -1)
			problem(w, http.StatusUnauthorized, "session ended, sign in again")
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		// The database extends the session on use, and the cookie must last as long.
		s.setCookie(w, cookie.Value, int(store.SessionLifetime.Seconds()))
		next(w, r, session)
	}
}

func (s *server) me(w http.ResponseWriter, r *http.Request, session store.Session) {
	user, err := s.db.User(r.Context(), session.UserID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	write(w, http.StatusOK, "application/json", user)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request, session store.Session) {
	if err := s.db.EndSession(r.Context(), session); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// localLogin signs in the single user of a self-hosted copy, without a password.
func (s *server) localLogin(w http.ResponseWriter, r *http.Request) {
	token, err := s.db.SignIn(r.Context(), "local", "owner", "Você")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setCookie(w, token, int(store.SessionLifetime.Seconds()))
	w.WriteHeader(http.StatusNoContent)
}

// localOnly refuses other host names. Without it, a malicious site could point its own domain
// to 127.0.0.1 (DNS rebinding) and use the local login as if it were the same origin.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !config.IsLocal(host) {
			problem(w, http.StatusForbidden, "local login only answers on localhost")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// The __Host- prefix makes the browser refuse the cookie if another subdomain tries to set it.
// It requires Secure, which plain HTTP on localhost does not have.
func (s *server) cookieName() string {
	if s.secure {
		return "__Host-session"
	}
	return "session"
}

// setCookie replaces a cookie already set in the same response, so logout wins over renewal.
func (s *server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	w.Header().Del("Set-Cookie")
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "error", err)
	problem(w, http.StatusInternalServerError, "unexpected error")
}
