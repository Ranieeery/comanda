// Package store holds every query the app runs against PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

// Open connects as the application role. It refuses to start when the schema is behind the
// binary, or when the role could read the rows of every user.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	s := &Store{pool: pool}
	if err := errors.Join(s.checkRole(ctx), s.checkSchema(ctx)); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close()                         { s.pool.Close() }
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// checkRole exists because PostgreSQL skips Row-Level Security, without any warning, for
// superusers, for roles with BYPASSRLS and for the owner of each table. Being a member of such
// a role is as bad, since SET ROLE would switch to it.
func (s *Store) checkRole(ctx context.Context) error {
	var role string
	var bypasses bool
	err := s.pool.QueryRow(ctx, `
		SELECT current_user::text, EXISTS (
			SELECT FROM pg_roles r
			WHERE pg_has_role(current_user, r.oid, 'MEMBER') AND (r.rolsuper OR r.rolbypassrls OR EXISTS (
				SELECT FROM pg_class c
				WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
					AND c.relowner = r.oid)))`).Scan(&role, &bypasses)
	if err != nil {
		return fmt.Errorf("check database role: %w", err)
	}
	if bypasses {
		return fmt.Errorf("DATABASE_URL connects as %q, which can ignore Row-Level Security: use comanda_app", role)
	}
	return nil
}

// as runs fn in a transaction that only sees the rows of the user. Every query on user data
// goes through it and still filters by user_id: Row-Level Security is the second barrier.
func (s *Store) as(ctx context.Context, userID uuid.UUID, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// The last argument limits the setting to this transaction, so it never reaches the
		// next user of the pooled connection.
		if _, err := tx.Exec(ctx, `SELECT set_config('app.user_id', $1, true)`, userID.String()); err != nil {
			return err
		}
		return fn(tx)
	})
}
