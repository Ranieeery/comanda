package store

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Ranieeery/comanda/internal/date"
	"github.com/Ranieeery/comanda/internal/push"
)

// PushDevice is a session that wants notifications.
type PushDevice struct {
	SessionID uuid.UUID
	Access    []byte // see Login
	push.Device
	NotifiedOn *date.Date // the last day that was already looked at
}

// PushKey signs the notifications of the user. It is created the first time.
func (s *Store) PushKey(ctx context.Context, userID uuid.UUID) (key []byte, err error) {
	err = s.as(ctx, userID, func(tx pgx.Tx) error {
		const find = `SELECT key FROM push_keys WHERE user_id = $1`
		if err := tx.QueryRow(ctx, find, userID).Scan(&key); !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		created, err := push.NewKey()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO push_keys (user_id, key) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, created); err != nil {
			return err
		}
		return tx.QueryRow(ctx, find, userID).Scan(&key) // another request may have been faster
	})
	return key, err
}

// PushDevices lists the ones whose session did not expire.
func (s *Store) PushDevices(ctx context.Context, userID uuid.UUID) ([]PushDevice, error) {
	return list[PushDevice](ctx, s, userID, `
		SELECT d.session_id, s.access, d.endpoint, d.public_key, d.secret, d.notified_on
		FROM push_devices d JOIN sessions s ON s.user_id = d.user_id AND s.id = d.session_id
		WHERE d.user_id = $1 AND s.expires_at > now() ORDER BY d.session_id`)
}

// PushDevice is the one of a session, or ErrNotFound.
func (s *Store) PushDevice(ctx context.Context, session Session) (push.Device, error) {
	return one[push.Device](ctx, s, session.UserID, `
		SELECT endpoint, public_key, secret FROM push_devices WHERE user_id = $1 AND session_id = $2`, session.ID)
}

func (s *Store) SavePushDevice(ctx context.Context, session Session, d push.Device) error {
	return s.as(ctx, session.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO push_devices (user_id, session_id, endpoint, public_key, secret) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, session_id) DO UPDATE SET endpoint = $3, public_key = $4, secret = $5`,
			session.UserID, session.ID, d.Endpoint, d.PublicKey, d.Secret)
		return err
	})
}

// DeletePushDevice does nothing when there is none.
func (s *Store) DeletePushDevice(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM push_devices WHERE user_id = $1 AND session_id = $2`, userID, sessionID)
		return err
	})
}

// PushUsers are the ones with some device that wants notifications.
func (s *Store) PushUsers(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `SELECT push_users()`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// Notified records that a device already knows about everything until this day.
func (s *Store) Notified(ctx context.Context, userID, sessionID uuid.UUID, day date.Date) error {
	return s.as(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE push_devices SET notified_on = $3 WHERE user_id = $1 AND session_id = $2`, userID, sessionID, day)
		return err
	})
}
