// Package config loads the settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL string // connects as comanda_app, never as the owner of the tables
	Addr        string
	PublicURL   *url.URL // what the browser opens
	LocalLogin  bool     // anyone who reaches the server is the owner

	// Google login is off when the three are empty.
	GoogleClientID, GoogleClientSecret string
	AllowedEmails                      []string // in lower case

	ProxySecret string // when set, only the proxy that knows it gets in
}

// Load reads the environment and reports every invalid setting at once.
func Load() (Config, error) {
	l := loader{}
	c := Config{
		DatabaseURL: l.required("DATABASE_URL"),
		Addr:        Addr(),
		LocalLogin:  l.boolean("LOCAL_LOGIN"),

		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),

		ProxySecret: os.Getenv("PROXY_SECRET"),
	}
	if c.ProxySecret != "" && len(c.ProxySecret) < 32 {
		l.fail("PROXY_SECRET must have at least 32 characters")
	}
	for email := range strings.SplitSeq(strings.ToLower(os.Getenv("ALLOWED_EMAILS")), ",") {
		if email = strings.TrimSpace(email); email == "" {
			continue
		}
		if name, domain, ok := strings.Cut(email, "@"); !ok || name == "" || domain == "" || strings.ContainsAny(domain, "@ ") {
			l.fail("ALLOWED_EMAILS must be a list such as ana@example.com,bia@example.com")
			break
		}
		c.AllowedEmails = append(c.AllowedEmails, email)
	}
	if id, secret, emails := c.GoogleClientID != "", c.GoogleClientSecret != "", len(c.AllowedEmails) > 0; id != secret || id != emails {
		l.fail("Google login needs GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET and ALLOWED_EMAILS together")
	}
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil {
		l.fail("ADDR must be host:port, such as 127.0.0.1:8090 or :8080")
	}
	cloudRun := os.Getenv("K_SERVICE") != "" // set by Cloud Run

	public := os.Getenv("PUBLIC_URL")
	if public == "" && !cloudRun { // a wrong guess there would turn off the Secure cookie
		public = "http://localhost:8090"
	}
	u, err := url.Parse(public)
	switch {
	case err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https"):
		l.fail("PUBLIC_URL must be a URL such as https://comanda.example.com")
	case strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil:
		l.fail("PUBLIC_URL must have only the address, such as https://comanda.example.com")
	case u.Scheme == "http" && !IsLocal(u.Hostname()):
		l.fail("PUBLIC_URL must use https outside this machine")
	case c.LocalLogin && !IsLocal(u.Hostname()):
		l.fail("LOCAL_LOGIN has no password and only works when PUBLIC_URL is localhost")
	}
	if c.LocalLogin && cloudRun {
		l.fail("LOCAL_LOGIN has no password and cannot run on Cloud Run")
	}
	// Inside a container the server must listen on every interface, and only the port mapping
	// keeps the network out. The server cannot see that mapping, so someone has to vouch for it.
	if c.LocalLogin && !IsLocal(host) && !l.boolean("LOCAL_LOGIN_PORT_IS_PRIVATE") {
		l.fail("LOCAL_LOGIN has no password and ADDR is open to the network: listen on 127.0.0.1")
	}
	if u != nil { // written as browsers send it, because the login compares the two
		u.Path = ""
		u.Host = strings.ToLower(u.Host)
		if port := u.Port(); (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
			u.Host = strings.TrimSuffix(u.Host, ":"+port)
		}
	}
	c.PublicURL = u
	return c, errors.Join(l.errs...)
}

// IsLocal reports whether the host name can only mean this machine.
func IsLocal(host string) bool {
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}

// Addr is where the server listens. By default, only this machine can reach it.
func Addr() string {
	if v := os.Getenv("ADDR"); v != "" {
		return v
	}
	return "127.0.0.1:8090"
}

type loader struct{ errs []error }

func (l *loader) fail(format string, args ...any) {
	l.errs = append(l.errs, fmt.Errorf(format, args...))
}

func (l *loader) required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		l.fail("%s is required", key)
	}
	return v
}

func (l *loader) boolean(key string) bool {
	v := os.Getenv(key)
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.fail("%s must be true or false", key)
	}
	return b
}
