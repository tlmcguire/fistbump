package store

import (
	"context"
	"encoding/json"
	"time"
)

type SavedSearchSchedule struct {
	SearchID      int64           `json:"search_id"`
	IntervalHours int             `json:"interval_hours"`
	NextRunAt     string          `json:"next_run_at"`
	LastRunAt     *string         `json:"last_run_at"`
	LastError     string          `json:"last_error,omitempty"`
	LatestResult  json.RawMessage `json:"latest_result,omitempty"`
}

const scheduleColumns = "search_id, interval_hours, next_run_at, last_run_at, last_error"

func scanSchedule(row scanner, result bool) (SavedSearchSchedule, error) {
	var s SavedSearchSchedule
	var raw string
	fields := []any{&s.SearchID, &s.IntervalHours, &s.NextRunAt, &s.LastRunAt, &s.LastError}
	if result {
		fields = append(fields, &raw)
	}
	err := row.Scan(fields...)
	if result && err == nil {
		s.LatestResult = json.RawMessage(raw)
	}
	return s, mapErr(err)
}

func (s *Store) SavedSearchSchedules(ctx context.Context) ([]SavedSearchSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+scheduleColumns+` FROM saved_search_schedules ORDER BY search_id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []SavedSearchSchedule{}
	for rows.Next() {
		row, err := scanSchedule(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) SavedSearchSchedule(ctx context.Context, id int64) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `SELECT `+scheduleColumns+`, latest_result
		FROM saved_search_schedules WHERE search_id = ?`, id), true)
}

func (s *Store) SetSavedSearchSchedule(ctx context.Context, id int64, hours int, now time.Time) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `INSERT INTO saved_search_schedules (search_id, interval_hours, next_run_at)
		VALUES (?, ?, ?) ON CONFLICT(search_id) DO UPDATE SET
		next_run_at = CASE WHEN interval_hours = excluded.interval_hours THEN next_run_at ELSE excluded.next_run_at END,
		interval_hours = excluded.interval_hours RETURNING `+scheduleColumns, id, hours, now.UTC().Format(stampLayout)), false)
}

func (s *Store) DisableSavedSearchSchedule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM saved_search_schedules WHERE search_id = ?`, id)
	return mapErr(err)
}

// ClaimSavedSearch advances the due time atomically. A restart cannot replay a run
// that was already claimed, and a missed interval causes one catch-up check.
func (s *Store) ClaimSavedSearch(ctx context.Context, now time.Time) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `UPDATE saved_search_schedules SET
		next_run_at = strftime('%Y-%m-%dT%H:%M:%SZ', ?, '+' || interval_hours || ' hours')
		WHERE search_id = (SELECT search_id FROM saved_search_schedules WHERE next_run_at <= ?
			ORDER BY next_run_at, search_id LIMIT 1) RETURNING `+scheduleColumns,
		now.UTC().Format(stampLayout), now.UTC().Format(stampLayout)), false)
}

func (s *Store) FinishSavedSearchSchedule(ctx context.Context, claim SavedSearchSchedule, now time.Time, snapshot json.RawMessage, failure string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE saved_search_schedules SET last_run_at = ?, last_error = ?,
		latest_result = COALESCE(?, latest_result) WHERE search_id = ? AND next_run_at = ?`,
		now.UTC().Format(stampLayout), failure, nullableSnapshot(snapshot), claim.SearchID, claim.NextRunAt)
	return mapErr(err)
}

func nullableSnapshot(snapshot json.RawMessage) any {
	if snapshot == nil {
		return nil
	}
	return string(snapshot)
}
