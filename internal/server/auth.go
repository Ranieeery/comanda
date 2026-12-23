package server

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/Ranieeery/comanda/internal/config"
	"github.com/Ranieeery/comanda/internal/store"
)

const (
	sessionCookie = "session"
	loginCookie   = "login"
)

type sessionHandler func(http.ResponseWriter, *http.Request, store.Session)

// signedIn only calls next when the request carries a valid session.
func (s *server) signedIn(next sessionHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.cookieName(sessionCookie))
		if err != nil {
			problem(w, http.StatusUnauthorized, "sign in first")
			return
		}
		session, err := s.db.Session(r.Context(), cookie.Value)
		if err == nil && !s.mayEnter(session.Access) { // the email left the list since the login
			if err = s.db.EndSession(r.Context(), session); err == nil {
				err = store.ErrNoSession
			}
		}
		if errors.Is(err, store.ErrNoSession) {
			s.setCookie(w, sessionCookie, "", -1)
			problem(w, http.StatusUnauthorized, "session ended, sign in again")
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		// The database extends the session on use, and the cookie must last as long.
		s.setCookie(w, sessionCookie, cookie.Value, int(store.SessionLifetime.Seconds()))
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
	s.setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// methods tells the sign-in screen what to offer.
func (s *server) methods(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, "application/json", map[string]bool{"google": s.google, "local": s.local})
}

// localLogin signs in the single user of a self-hosted copy, without a password.
func (s *server) localLogin(w http.ResponseWriter, r *http.Request) {
	token, err := s.db.SignIn(r.Context(), "local", "owner", "Você", store.Login{Device: device(r.UserAgent())})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.startSession(w, r, token)
	w.WriteHeader(http.StatusNoContent)
}

// startSession also ends the one that the browser had, which it would forget.
func (s *server) startSession(w http.ResponseWriter, r *http.Request, token string) {
	if cookie, err := r.Cookie(s.cookieName(sessionCookie)); err == nil {
		old, err := s.db.Session(r.Context(), cookie.Value)
		if err == nil {
			err = s.db.EndSession(r.Context(), old)
		}
		if err != nil && !errors.Is(err, store.ErrNoSession) {
			slog.WarnContext(r.Context(), "the previous session was not ended", "error", err)
		}
	}
	s.setCookie(w, sessionCookie, token, int(store.SessionLifetime.Seconds()))
}

// mayEnter checks a session against the list of emails of today. Without an email, it came from
// the local login.
func (s *server) mayEnter(access []byte) bool {
	if access == nil {
		return s.local || !s.google
	}
	return s.access[string(access)]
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
func (s *server) cookieName(name string) string {
	if s.secure {
		return "__Host-" + name
	}
	return name
}

// setCookie replaces a cookie already set in the same response, so logout wins over renewal.
func (s *server) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	name = s.cookieName(name)
	h := w.Header()
	h["Set-Cookie"] = slices.DeleteFunc(h["Set-Cookie"], func(c string) bool { return strings.HasPrefix(c, name+"=") })
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "route", r.Pattern, "error", err)
	problem(w, http.StatusInternalServerError, "unexpected error")
}
