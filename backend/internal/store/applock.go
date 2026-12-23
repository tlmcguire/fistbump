package store

import (
	"context"
	"database/sql"
	"errors"
)

// The app lock keeps one settings row, lock.password_hash, written only through these methods: it is not a
// known setting, so GET/PUT /v1/settings never show or change it, and the export skips any name with
// "password" in it.
const lockHashKey = "lock.password_hash"

// LockHash returns the stored password hash, or "" when no lock is set.
func (s *Store) LockHash(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, lockHashKey).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, mapErr(err)
}

// SetLockHash stores the hash; an empty hash removes the lock.
func (s *Store) SetLockHash(ctx context.Context, hash string) error {
	if hash == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, lockHashKey)
		return mapErr(err)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
  ON CONFLICT(key) DO UPDATE SET value = excluded.value`, lockHashKey, hash)
	return mapErr(err)
}
