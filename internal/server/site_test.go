package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSite(t *testing.T) {
	built := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><p>app")},
		"assets/index-abc.js":  {Data: []byte("1")},
		"manifest.webmanifest": {Data: []byte("{}")},
	}
	for _, c := range []struct {
		method, path       string
		status             int
		contentType, cache string
	}{
		{"GET", "/", 200, "text/html", "no-cache"},
		{"HEAD", "/", 200, "text/html", "no-cache"},
		{"GET", "/assets/index-abc.js", 200, "text/javascript", "immutable"},
		{"GET", "/manifest.webmanifest", 200, "application/manifest+json", "no-cache"},
		{"GET", "/assets/", 404, "application/problem+json", "no-store"}, // no listing
		{"GET", "/assets/old.js", 404, "application/problem+json", "no-store"},
		{"POST", "/", 405, "application/problem+json", "no-store"},
		{"GET", "/api/nothing", 404, "application/problem+json", "no-store"},
	} {
		w := httptest.NewRecorder()
		New(nil, Options{Site: built}).ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
		h := w.Header()
		if w.Code != c.status || !strings.HasPrefix(h.Get("Content-Type"), c.contentType) || !strings.Contains(h.Get("Cache-Control"), c.cache) {
			t.Errorf("%s %s: got %d, %q, %q", c.method, c.path, w.Code, h.Get("Content-Type"), h.Get("Cache-Control"))
		}
	}

	w := httptest.NewRecorder()
	New(nil, Options{Site: fstest.MapFS{}}).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "npm run build") {
		t.Errorf("without the front end: %d %s", w.Code, w.Body)
	}
}
