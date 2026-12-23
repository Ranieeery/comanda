package server

import (
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"
	"time"
)

func TestOnlyThroughTheProxy(t *testing.T) {
	public, _ := url.Parse("https://comanda.example.com")
	h := New(nil, Options{
		Secure: true, Site: fstest.MapFS{"index.html": {Data: []byte("<p>")}},
		Proxy: &Proxy{Secret: "secret", PublicURL: public},
	})
	for _, c := range []struct {
		name, method, path, secret, origin string
		status                             int
	}{
		{"through the proxy", "GET", "/", "secret", "", 200},
		{"straight to the service", "GET", "/", "", "", 403},
		{"wrong secret", "GET", "/", "Secret", "", 403},
		{"health check of the platform", "GET", "/health", "", "", 200},
		{"database check", "GET", "/ready", "", "", 403},
		// An old browser only sends Origin, which has to match the public host: 401 is past that check.
		{"same site, old browser", "POST", "/api/auth/logout", "secret", "https://comanda.example.com", 401},
		{"another site, old browser", "POST", "/api/auth/logout", "secret", "https://evil.example", 403},
	} {
		r := httptest.NewRequest(c.method, "https://app.run.app"+c.path, nil)
		r.Header.Set("X-Proxy-Secret", c.secret)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s: got %d, want %d: %s", c.name, w.Code, c.status, w.Body)
		}
	}
}

func TestLoginLimit(t *testing.T) {
	public, _ := url.Parse("https://comanda.example.com")
	h := New(nil, Options{Google: &GoogleLogin{PublicURL: public, Provider: Google}, Proxy: &Proxy{Secret: "s", PublicURL: public}})
	login := func(address string) int {
		r := httptest.NewRequest("GET", "/api/auth/google", nil)
		r.Header.Set("X-Proxy-Secret", "s")
		r.Header.Set("X-Client-IP", address)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := range loginsPerMinute {
		if got := login("203.0.113.7"); got != 303 {
			t.Fatalf("login %d answers %d", i+1, got)
		}
	}
	if got := login("203.0.113.7"); got != 429 {
		t.Errorf("past the limit: %d", got)
	}
	if got := login("2001:db8::1"); got != 303 {
		t.Errorf("another person was limited too: %d", got)
	}

	var l loginLimit
	now := time.Now()
	for range loginsPerMinute + 1 {
		l.allow("a", now)
	}
	if l.allow("a", now.Add(59*time.Second)) || !l.allow("a", now.Add(time.Minute)) {
		t.Error("the limit does not end after a minute")
	}
}
