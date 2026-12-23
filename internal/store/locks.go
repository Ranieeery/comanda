package store

import (
	"context"
	"crypto/rand"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ErrNoChallenge means that there is nothing to answer, or that it took too long.
var ErrNoChallenge = errors.New("ask for another challenge")

// LockChallenge gives something new for the device to sign.
func (s *Store) LockChallenge(ctx context.Context, session Session) ([]byte, error) {
	challenge := make([]byte, 32)
	rand.Read(challenge) // never fails
	return challenge, s.lock(ctx, session, `
		INSERT INTO locks (user_id, session_id, challenge, challenge_until) VALUES ($1, $2, $3, now() + interval '5 minutes')
		ON CONFLICT (user_id, session_id) DO UPDATE SET challenge = $3, challenge_until = now() + interval '5 minutes'`, challenge)
}

// TakeChallenge gives the last one, which works only once, and the key of the lock, if it is on.
func (s *Store) TakeChallenge(ctx context.Context, session Session) (challenge, key []byte, err error) {
	err = s.as(ctx, session.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			UPDATE locks SET challenge = NULL, challenge_until = NULL
			WHERE user_id = $1 AND session_id = $2 AND challenge_until > now()
			RETURNING old.challenge, public_key`, session.UserID, session.ID).Scan(&challenge, &key)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoChallenge
	}
	return challenge, key, err
}

// SetLock turns it on, or changes the key.
func (s *Store) SetLock(ctx context.Context, session Session, credential, key []byte) error {
	return s.lock(ctx, session, `
		INSERT INTO locks (user_id, session_id, credential, public_key, unlocked_until) VALUES ($1, $2, $3, $4, now() + interval '7 minutes')
		ON CONFLICT (user_id, session_id) DO UPDATE SET credential = $3, public_key = $4, unlocked_until = now() + interval '7 minutes'`, credential, key)
}

func (s *Store) OpenLock(ctx context.Context, session Session) error {
	return s.lock(ctx, session, `
		UPDATE locks SET unlocked_until = now() + interval '7 minutes' WHERE user_id = $1 AND session_id = $2 AND credential IS NOT NULL`)
}

func (s *Store) DeleteLock(ctx context.Context, session Session) error {
	return s.lock(ctx, session, `DELETE FROM locks WHERE user_id = $1 AND session_id = $2`)
}

// MoveLock takes the lock to a newer session of the same browser. Without it, signing in again
// would open the app of whoever has the phone in hand.
func (s *Store) MoveLock(ctx context.Context, from, to Session) error {
	return s.lock(ctx, from, `UPDATE locks SET session_id = $3 WHERE user_id = $1 AND session_id = $2`, to.ID)
}

func (s *Store) lock(ctx context.Context, session Session, sql string, args ...any) error {
	return s.as(ctx, session.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, append([]any{session.UserID, session.ID}, args...)...)
		return err
	})
}
