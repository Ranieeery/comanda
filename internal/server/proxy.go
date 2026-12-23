package server

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Proxy is the only way in when the service has a public address of its own besides PublicURL.
// See deploy/worker.js.
type Proxy struct {
	Secret    string
	PublicURL *url.URL
}

// onlyThrough refuses requests that did not come through the proxy, and restores what the
// proxy changed: the host that the browser asked for and the address of the person.
func onlyThrough(p Proxy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Proxy-Secret")), []byte(p.Secret)) != 1 {
			problem(w, http.StatusForbidden, "use "+p.PublicURL.String())
			return
		}
		r.Host = p.PublicURL.Host
		r.RemoteAddr = net.JoinHostPort(r.Header.Get("X-Client-IP"), "0")
		next.ServeHTTP(w, r)
	})
}

const loginsPerMinute = 20

// loginLimit counts the logins of each address in memory, which is enough for one instance.
type loginLimit struct {
	mu    sync.Mutex
	since time.Time
	count map[string]int
}

func (l *loginLimit) allow(address string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.since) >= time.Minute {
		l.since, l.count = now, map[string]int{}
	}
	l.count[address]++
	return l.count[address] <= loginsPerMinute
}

func (s *server) limitLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		address, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !s.logins.allow(address, time.Now()) {
			w.Header().Set("Retry-After", "60")
			problem(w, http.StatusTooManyRequests, "too many logins, wait a minute")
			return
		}
		next(w, r)
	}
}
