package store

import (
	"context"
	"errors"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func scanInterview(row interface{ Scan(...any) error }) (models.Interview, error) {
	var i models.Interview
	err := row.Scan(&i.ID, &i.ApplicationID, &i.StartsAt, &i.Timezone, &i.DurationMinutes, &i.Label, &i.CreatedAt, &i.UpdatedAt)
	return i, mapErr(err)
}

func (s *Store) CreateInterview(ctx context.Context, appID int64, startsAt, timezone string, duration int, label string) (models.Interview, error) {
	if duration <= 0 {
		duration = 60
	}
	ts := now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO interviews (application_id, starts_at, timezone, duration_minutes, label, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		appID, startsAt, timezone, duration, strings.TrimSpace(label), ts, ts)
	if err != nil {
		return models.Interview{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return scanInterview(s.db.QueryRowContext(ctx,
		`SELECT id, application_id, starts_at, timezone, duration_minutes, label, created_at, updated_at FROM interviews WHERE id = ?`, id))
}

func (s *Store) ListInterviews(ctx context.Context, appID int64) ([]models.Interview, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, application_id, starts_at, timezone, duration_minutes, label, created_at, updated_at FROM interviews WHERE application_id = ? ORDER BY starts_at`, appID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Interview{}
	for rows.Next() {
		i, err := scanInterview(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, i)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) NextInterview(ctx context.Context) (models.Interview, bool, error) {
	i, err := scanInterview(s.db.QueryRowContext(ctx,
		`SELECT id, application_id, starts_at, timezone, duration_minutes, label, created_at, updated_at FROM interviews WHERE starts_at >= ? ORDER BY starts_at LIMIT 1`, now()))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return models.Interview{}, false, nil
		}
		return models.Interview{}, false, mapErr(err)
	}
	return i, true, nil
}
