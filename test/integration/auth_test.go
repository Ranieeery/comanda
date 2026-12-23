package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
)

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c *client) do(method, path string, edit ...func(*http.Request)) *http.Response {
	c.t.Helper()
	r := httptest.NewRequest(method, "http://localhost:8090"+path, nil)
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	for _, e := range edit {
		e(r)
	}
	var sent bytes.Buffer
	r.Body = io.NopCloser(io.TeeReader(r.Body, &sent))
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	res := w.Result()
	followsContract(c.t, r, sent.Bytes(), res)
	for _, cookie := range res.Cookies() {
		c.cookie = cookie
		if cookie.MaxAge < 0 {
			c.cookie = nil
		}
	}
	return res
}

func (c *client) want(status int, method, path string, edit ...func(*http.Request)) {
	c.t.Helper()
	if res := c.do(method, path, edit...); res.StatusCode != status {
		c.t.Errorf("%s %s: got %d, want %d", method, path, res.StatusCode, status)
	}
}

var local = &url.URL{Scheme: "http", Host: "localhost:8090"}

func newClient(t *testing.T) (*client, *store.Store, database) {
	t.Helper()
	db := migratedDatabase(t)
	s := open(t, db.app)
	return &client{t: t, h: server.New(s, server.Options{LocalLogin: true, PublicURL: local})}, s, db
}

func TestLocalLoginAndLogout(t *testing.T) {
	t.Parallel()
	c, _, db := newClient(t)
	c.want(http.StatusUnauthorized, "GET", "/api/me")
	c.want(http.StatusNoContent, "POST", "/api/auth/local")
	if c.cookie == nil || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteLaxMode || c.cookie.Path != "/" {
		t.Fatalf("session cookie: %+v", c.cookie)
	}
	token := c.cookie.Value
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE token_hash = sha256($1)`, []byte(token)); n != 1 {
		t.Error("the database does not have the hash of the token")
	}

	first := c.user()
	c.want(http.StatusNoContent, "POST", "/api/auth/logout")
	if c.cookie != nil {
		t.Error("logout kept the cookie")
	}
	c.want(http.StatusUnauthorized, "GET", "/api/me", func(r *http.Request) { // a stolen copy
		r.AddCookie(&http.Cookie{Name: "session", Value: token})
	})

	c.want(http.StatusNoContent, "POST", "/api/auth/local")
	if again := c.user(); again != first {
		t.Errorf("a second login is another user: %v and %v", first, again)
	}
}

func (c *client) user() (u store.User) {
	c.t.Helper()
	res := c.do("GET", "/api/me")
	if res.StatusCode != http.StatusOK {
		c.t.Fatalf("GET /api/me: %d", res.StatusCode)
	}
	must(c.t, json.NewDecoder(res.Body).Decode(&u))
	return u
}

func TestSessionLifetime(t *testing.T) {
	t.Parallel()
	c, _, db := newClient(t)
	admin := connect(t, db.admin)
	c.want(http.StatusNoContent, "POST", "/api/auth/local")

	exec(t, admin, `UPDATE sessions SET last_seen_at = now() - interval '2 days', expires_at = now() + interval '1 day'`)
	c.want(http.StatusOK, "GET", "/api/me")
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE expires_at > now() + interval '29 days'`); n != 1 {
		t.Error("using the session did not extend it")
	}

	exec(t, admin, `UPDATE sessions SET expires_at = now() - interval '1 second'`)
	c.want(http.StatusUnauthorized, "GET", "/api/me")
	c.want(http.StatusNoContent, "POST", "/api/auth/local")
	if n := count(t, db, `SELECT count(*) FROM sessions`); n != 1 {
		t.Errorf("%d sessions: the expired one was not removed", n)
	}
}

func TestOtherSitesCannotUseTheAPI(t *testing.T) {
	t.Parallel()
	c, _, _ := newClient(t)
	crossSite := func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }
	oldBrowser := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	rebound := func(r *http.Request) { r.Host = "evil.example:8090" }

	c.want(http.StatusForbidden, "POST", "/api/auth/local", crossSite)
	c.want(http.StatusForbidden, "POST", "/api/auth/local", oldBrowser)
	c.want(http.StatusForbidden, "POST", "/api/auth/local", rebound)
	c.want(http.StatusNoContent, "POST", "/api/auth/local")
	c.want(http.StatusForbidden, "POST", "/api/auth/logout", crossSite)
	c.want(http.StatusForbidden, "GET", "/api/me", rebound)
	c.want(http.StatusOK, "GET", "/api/me")
}

func TestLocalLoginIsOffByDefault(t *testing.T) {
	t.Parallel()
	s := open(t, migratedDatabase(t).app)
	c := &client{t: t, h: server.New(s, server.Options{Secure: true})}
	c.want(http.StatusNotFound, "POST", "/api/auth/local")

	// Over HTTPS, only the protected cookie name counts.
	token, err := s.SignIn(t.Context(), "test", "ana", "Ana", store.Login{})
	must(t, err)
	c.want(http.StatusUnauthorized, "GET", "/api/me", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "session", Value: token})
	})
	c.want(http.StatusOK, "GET", "/api/me", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
	})
	if c.cookie == nil || !c.cookie.Secure {
		t.Errorf("cookie over HTTPS: %+v", c.cookie)
	}
}

func TestFirstLoginsAtTheSameTimeCreateOneUser(t *testing.T) {
	t.Parallel()
	_, s, db := newClient(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := s.SignIn(t.Context(), "test", "ana", "Ana", store.Login{}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := count(t, db, `SELECT count(*) FROM users`); n != 1 {
		t.Errorf("%d users", n)
	}
}
