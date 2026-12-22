// Package integration exercises the app against a real PostgreSQL. Every test has its own
// database in one shared container, so they run in parallel.
package integration

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Ranieeery/comanda/internal/store"
)

var adminURL string // superuser of the shared container

func TestMain(m *testing.M) {
	ctx := context.Background()
	pg, err := postgres.Run(ctx, "postgres:18-alpine", postgres.BasicWaitStrategies())
	if err == nil {
		adminURL, err = pg.ConnectionString(ctx, "sslmode=disable")
	}
	if err == nil {
		err = createRoles(ctx)
	}
	code := 1
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not start PostgreSQL:", err)
	} else {
		code = m.Run()
	}
	testcontainers.TerminateContainer(pg)
	os.Exit(code)
}

// The owner is not a superuser, as in a hosted database.
func createRoles(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `
		CREATE ROLE comanda_owner LOGIN PASSWORD 'test';
		CREATE ROLE comanda_app LOGIN PASSWORD 'test';
		CREATE ROLE bypasses BYPASSRLS;
		CREATE ROLE member_of_bypasses LOGIN PASSWORD 'test' IN ROLE bypasses, comanda_app`)
	return err
}

type database struct{ admin, owner, app, member string } // connection URLs, one per role

func emptyDatabase(t *testing.T) database {
	t.Helper()
	name := "t" + strings.ReplaceAll(uuid.New().String(), "-", "")
	conn := connect(t, adminURL)
	exec(t, conn, "CREATE DATABASE "+name+" OWNER comanda_owner")

	as := func(user *url.Userinfo) string {
		u, err := url.Parse(adminURL)
		must(t, err)
		u.Path = "/" + name
		if user != nil {
			u.User = user
		}
		return u.String()
	}
	return database{
		admin: as(nil),
		owner: as(url.UserPassword("comanda_owner", "test")),
		app:   as(url.UserPassword("comanda_app", "test")),

		member: as(url.UserPassword("member_of_bypasses", "test")),
	}
}

func migratedDatabase(t *testing.T) database {
	t.Helper()
	db := emptyDatabase(t)
	_, err := store.Migrate(t.Context(), db.owner)
	must(t, err)
	return db
}

func open(t *testing.T, url string) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), url)
	must(t, err)
	t.Cleanup(s.Close)
	return s
}

func connect(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), url)
	must(t, err)
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

func exec(t *testing.T, conn *pgx.Conn, sql string, args ...any) {
	t.Helper()
	_, err := conn.Exec(t.Context(), sql, args...)
	must(t, err)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
