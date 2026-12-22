// Package store holds every query the app runs against PostgreSQL.
package store

import (
	"context"
	"errors"
	"fmt"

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
// superusers, for roles with BYPASSRLS and for the owner of each table.
func (s *Store) checkRole(ctx context.Context) error {
	var role string
	var bypasses bool
	err := s.pool.QueryRow(ctx, `
		SELECT r.rolname, r.rolsuper OR r.rolbypassrls OR EXISTS (
			SELECT FROM pg_class c
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p')
				AND pg_has_role(r.oid, c.relowner, 'MEMBER'))
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&role, &bypasses)
	if err != nil {
		return fmt.Errorf("check database role: %w", err)
	}
	if bypasses {
		return fmt.Errorf("DATABASE_URL connects as %q, which ignores Row-Level Security: use comanda_app", role)
	}
	return nil
}
