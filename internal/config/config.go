// Package config loads the settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
)

type Config struct {
	DatabaseURL string // connects as comanda_app, never as the owner of the tables
	Addr        string
}

// Load reads the environment and reports every invalid setting at once.
func Load() (Config, error) {
	l := loader{}
	c := Config{
		DatabaseURL: l.required("DATABASE_URL"),
		Addr:        Addr(),
	}
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		l.fail("ADDR must be host:port, such as 127.0.0.1:8090 or :8080")
	}
	return c, errors.Join(l.errs...)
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
