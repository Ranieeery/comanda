package integration

import (
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ranieeery/comanda/internal/store"
)

// Every future table must be isolated too. This test fails when a migration forgets it.
func TestEveryTableIsIsolated(t *testing.T) {
	t.Parallel()
	conn := connect(t, migratedDatabase(t).admin)
	rows, err := conn.Query(t.Context(), `
		SELECT c.relname FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
			AND c.relname <> 'schema_migrations'
			AND NOT (c.relrowsecurity AND EXISTS (SELECT FROM pg_policy p WHERE p.polrelid = c.oid))`)
	must(t, err)
	exposed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	if len(exposed) > 0 {
		t.Errorf("tables without Row-Level Security: %v", exposed)
	}
}

// The queries below have no user filter on purpose: they stand for a bug in the code.
func TestForgottenFilterDoesNotLeak(t *testing.T) {
	t.Parallel()
	db := migratedDatabase(t)
	s := open(t, db.app)
	ana, bia := signIn(t, s, "ana"), signIn(t, s, "bia")
	conn := connect(t, db.app)

	for _, table := range []string{"users", "identities", "sessions"} {
		column := "user_id"
		if table == "users" {
			column = "id"
		}
		seesOnlyOwnRows(t, conn, ana.UserID, table, column)
	}

	asUser(t, conn, ana.UserID, func(tx pgx.Tx) {
		tag, err := tx.Exec(t.Context(), `DELETE FROM sessions`)
		must(t, err)
		if tag.RowsAffected() != 1 {
			t.Errorf("Ana deleted %d sessions", tag.RowsAffected())
		}
	})
	if n := count(t, db, `SELECT count(*) FROM sessions WHERE user_id = $1`, bia.UserID); n != 1 {
		t.Errorf("Bia has %d sessions after Ana deleted hers", n)
	}
}

// seesOnlyOwnRows reads a table where each user has rows, without a filter.
func seesOnlyOwnRows(t *testing.T, conn *pgx.Conn, user uuid.UUID, table, column string) {
	t.Helper()
	var total, others int
	asUser(t, conn, user, func(tx pgx.Tx) {
		must(t, tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE `+column+` <> $1) FROM `+table,
			user).Scan(&total, &others))
	})
	if total == 0 || others != 0 {
		t.Errorf("%s: the user sees %d rows, %d from other users", table, total, others)
	}
	// The connection served the user, and now has none.
	must(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM `+table).Scan(&total))
	if total != 0 {
		t.Errorf("%s: %d rows visible without a user", table, total)
	}
}

// The pool has one connection, so the second call reuses the one that served Ana.
func TestUserDoesNotStayOnThePooledConnection(t *testing.T) {
	t.Parallel()
	db := migratedDatabase(t)
	s := open(t, db.app+"&pool_max_conns=1")
	ana := signIn(t, s, "ana")
	exec(t, connect(t, db.admin), `
		CREATE OR REPLACE FUNCTION auth_session(p_token_hash bytea, p_lifetime interval)
		RETURNS TABLE (session_id uuid, session_user_id uuid, session_access bytea, session_created_at timestamptz,
			session_lock bytea, session_locked boolean) LANGUAGE plpgsql AS $$
		BEGIN
			IF app_user_id() IS NOT NULL THEN
				RAISE EXCEPTION 'the connection still belongs to %', app_user_id();
			END IF;
		END $$`)

	_, err := s.User(t.Context(), ana.UserID)
	must(t, err)
	if _, err := s.Session(t.Context(), "any"); !errors.Is(err, store.ErrNoSession) {
		t.Error(err)
	}
}

func TestAppRoleCannotEscape(t *testing.T) {
	t.Parallel()
	db := migratedDatabase(t)
	s := open(t, db.app)
	ana, bia := signIn(t, s, "ana"), signIn(t, s, "bia")
	conn := connect(t, db.app)

	for name, c := range map[string]struct {
		sql  string
		args []any
	}{
		"create a session for Bia": {`INSERT INTO sessions (user_id, token_hash, expires_at)
			VALUES ($1, sha256('x'), now() + interval '1 day')`, []any{bia.UserID}},
		"create a user":        {`INSERT INTO users (name) VALUES ('x')`, nil},
		"link a login to Bia":  {`INSERT INTO identities VALUES ('local', 'x', $1)`, []any{bia.UserID}},
		"turn off the barrier": {`ALTER TABLE sessions DISABLE ROW LEVEL SECURITY`, nil},
		"become the owner":     {`SET ROLE comanda_owner`, nil},
		"create a table":       {`CREATE TABLE x (id int)`, nil},
	} {
		tx, err := conn.Begin(t.Context())
		must(t, err)
		_, err = tx.Exec(t.Context(), `SELECT set_config('app.user_id', $1, true)`, ana.UserID.String())
		must(t, err)
		_, err = tx.Exec(t.Context(), c.sql, c.args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" { // insufficient_privilege
			t.Errorf("%s: got %v", name, err)
		}
		must(t, tx.Rollback(t.Context()))
	}
}

func signIn(t *testing.T, s *store.Store, subject string) store.Session {
	t.Helper()
	token, err := s.SignIn(t.Context(), "test", subject, subject, store.Login{})
	must(t, err)
	session, err := s.Session(t.Context(), token)
	must(t, err)
	return session
}

func asUser(t *testing.T, conn *pgx.Conn, id uuid.UUID, fn func(pgx.Tx)) {
	t.Helper()
	must(t, pgx.BeginFunc(t.Context(), conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT set_config('app.user_id', $1, true)`, id.String()); err != nil {
			return err
		}
		fn(tx)
		return nil
	}))
}

// count sees every row, as the superuser.
func count(t *testing.T, db database, sql string, args ...any) (n int) {
	t.Helper()
	must(t, connect(t, db.admin).QueryRow(t.Context(), sql, args...).Scan(&n))
	return n
}
