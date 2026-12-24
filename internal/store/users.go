package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
)

// SessionLifetime counts from the last use.
const SessionLifetime = 30 * 24 * time.Hour

var ErrNoSession = errors.New("no valid session")

type User struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
}

type Session struct {
	ID, UserID uuid.UUID
	Access     []byte // see Login
	CreatedAt  time.Time
	Lock       []byte // the credential that opens it, nil when there is no lock
	Locked     bool
}

// Login says where a session comes from.
type Login struct {
	Device string
	Access []byte // identifies the permission that let the person in, nil in the local login
}

// Device is where the user is signed in.
type Device struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Current    bool      `json:"current"`
}

// SignIn returns the token of a new session, creating the user on the first login. The caller
// must have verified the identity.
func (s *Store) SignIn(ctx context.Context, provider, subject, name string, login Login) (string, error) {
	var userID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT auth_sign_in($1, $2, $3)`, provider, subject, name).Scan(&userID); err != nil {
		return "", err
	}
	secret := make([]byte, 32)
	rand.Read(secret) // never fails
	token := base64.RawURLEncoding.EncodeToString(secret)

	return token, s.as(ctx, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now()`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO sessions (user_id, token_hash, expires_at, device, access) VALUES ($1, $2, now() + $3::interval, $4, $5)`,
			userID, hash(token), SessionLifetime, login.Device, login.Access)
		return err
	})
}

// Session recognizes the token and extends its life. It returns ErrNoSession when the token
// is unknown or expired.
func (s *Store) Session(ctx context.Context, token string) (Session, error) {
	var found Session
	err := s.pool.QueryRow(ctx, `SELECT session_id, session_user_id, session_access, session_created_at, session_lock, session_locked FROM auth_session($1, $2)`,
		hash(token), SessionLifetime).Scan(&found.ID, &found.UserID, &found.Access, &found.CreatedAt, &found.Lock, &found.Locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	return found, err
}

func (s *Store) EndSession(ctx context.Context, session Session) error {
	return s.as(ctx, session.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id = $2`, session.UserID, session.ID)
		return err
	})
}

// Devices lists the sessions, the last one used first. That moment is only updated once an hour.
func (s *Store) Devices(ctx context.Context, session Session) ([]Device, error) {
	return list[Device](ctx, s, session.UserID, `
		SELECT id, device, created_at, last_seen_at, id = $2 FROM sessions
		WHERE user_id = $1 AND expires_at > now() ORDER BY id <> $2, last_seen_at DESC, id`, session.ID)
}

func (s *Store) EndDevice(ctx context.Context, userID, id uuid.UUID) error {
	return s.delete(ctx, userID, `DELETE FROM sessions WHERE user_id = $1 AND id = $2`, id)
}

// DeleteUser removes the person and everything that belongs to them.
func (s *Store) DeleteUser(ctx context.Context, id uuid.UUID) error {
	return s.as(ctx, id, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, keepAll, id); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

func (s *Store) User(ctx context.Context, id uuid.UUID) (User, error) {
	var u User
	err := s.as(ctx, id, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id, name, timezone FROM users WHERE id = $1`, id).Scan(&u.ID, &u.Name, &u.Timezone)
	})
	return u, err
}

// The token has 256 random bits, so a slow password hash would add nothing.
func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
