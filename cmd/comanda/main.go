// Command comanda serves the personal finance app.
//
//	comanda [serve]      runs the API and the front end
//	comanda notify       tells what falls due tomorrow and who is late, once a day
//	comanda migrate      applies the pending database migrations
//	comanda healthcheck  asks a running server if it is ready
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ranieeery/comanda/internal/config"
	"github.com/Ranieeery/comanda/internal/server"
	"github.com/Ranieeery/comanda/internal/store"
	"github.com/Ranieeery/comanda/web"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	var err error
	switch command {
	case "serve":
		err = serve(ctx)
	case "notify":
		err = notify(ctx)
	case "migrate":
		err = migrate(ctx)
	case "healthcheck": // the image has no shell or curl
		err = healthcheck(ctx)
	default:
		err = errors.New("unknown command, use serve, notify, migrate or healthcheck")
	}
	if err != nil {
		slog.Error("comanda stopped", "command", command, "error", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if cfg.LocalLogin {
		slog.Warn("local login is on: whoever reaches this server is the owner")
	}
	options := options(cfg)
	options.Site = web.Files()
	if options.Google == nil && !cfg.LocalLogin {
		slog.Warn("no login is on: nobody can sign in")
	}
	if cfg.ProxySecret != "" {
		options.Proxy = &server.Proxy{Secret: cfg.ProxySecret, PublicURL: cfg.PublicURL}
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(db, options),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("comanda started", "addr", cfg.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Cloud Run kills the container 10 seconds after asking it to stop.
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	return srv.Shutdown(stop)
}

// options has what both serve and notify need.
func options(cfg config.Config) server.Options {
	o := server.Options{Secure: cfg.PublicURL.Scheme == "https", LocalLogin: cfg.LocalLogin, PublicURL: cfg.PublicURL}
	if cfg.GoogleClientID != "" {
		o.Google = &server.GoogleLogin{
			ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret,
			AllowedEmails: cfg.AllowedEmails, PublicURL: cfg.PublicURL, Provider: server.Google,
		}
	}
	// The push services ask for a contact, and refuse one that is not https.
	if o.Push.Contact = "https://github.com/Ranieeery/comanda"; o.Secure {
		o.Push.Contact = cfg.PublicURL.String()
	}
	return o
}

func notify(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return server.Notify(ctx, db, options(cfg), time.Now())
}

// migrate connects as the owner of the tables. The server never receives this URL.
func migrate(ctx context.Context) error {
	url := os.Getenv("MIGRATION_DATABASE_URL")
	if url == "" {
		return errors.New("MIGRATION_DATABASE_URL is required")
	}
	applied, err := store.Migrate(ctx, url)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	slog.Info("database is up to date", "applied", applied)
	return nil
}

func healthcheck(ctx context.Context) error {
	_, port, err := net.SplitHostPort(config.Addr())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/ready", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return nil
}
