package store

import (
	"context"
	"encoding/json"
	"time"
)

type SavedSearchSchedule struct {
	SearchID      int64   `json:"search_id"`
	IntervalHours int     `json:"interval_hours"`
	Paused        bool    `json:"paused,omitempty"`
	RunningAt     *string `json:"running_at,omitempty"`
	NextRunAt     string  `json:"next_run_at"`
	LastRunAt     *string `json:"last_run_at"`
	LastError     string  `json:"last_error,omitempty"`
	// OfflineQueuedAt is set when the last run found the app offline: the check is queued and
	// retries soon (round 5). The renderer badges it "queued" while set.
	OfflineQueuedAt *string         `json:"offline_queued_at,omitempty"`
	LatestChanges   json.RawMessage `json:"latest_changes,omitempty"`
	LatestResult    json.RawMessage `json:"latest_result,omitempty"`
	LatestNew       *int            `json:"latest_new,omitempty"`
	LatestChanged   *int            `json:"latest_changed,omitempty"`
	LatestPartial   bool            `json:"latest_partial,omitempty"`
	Shortlisted     int             `json:"shortlisted_count,omitempty"`
}

// Paused means the toggle is on and the resume date, if there is one, has not come (item 56). The date is the
// local calendar day, so a laptop that slept through it resumes on the first check after waking.
const schedulesPaused = `(EXISTS (SELECT 1 FROM settings WHERE key = 'search.schedules_paused' AND value = 'on')
	AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'search.schedules_resume_on' AND value <> '' AND value <= date('now', 'localtime')))`

func (s *Store) SavedSearchSchedulesPaused(ctx context.Context) (bool, error) {
	var paused bool
	err := s.db.QueryRowContext(ctx, `SELECT `+schedulesPaused).Scan(&paused)
	return paused, mapErr(err)
}

const scheduleColumns = "search_id, interval_hours, next_run_at, last_run_at, last_error, running_at, offline_queued_at"

func scanSchedule(row scanner, result bool) (SavedSearchSchedule, error) {
	var s SavedSearchSchedule
	var raw string
	fields := []any{&s.SearchID, &s.IntervalHours, &s.NextRunAt, &s.LastRunAt, &s.LastError, &s.RunningAt, &s.OfflineQueuedAt}
	if result {
		fields = append(fields, &raw, &s.Paused)
	}
	err := row.Scan(fields...)
	if result && err == nil {
		s.LatestResult = json.RawMessage(raw)
	}
	return s, mapErr(err)
}

func (s *Store) SavedSearchSchedules(ctx context.Context) ([]SavedSearchSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+scheduleColumns+`,
		CASE WHEN json_type(latest_result) = 'object' THEN COALESCE(json_extract(latest_result, '$.new_since_last_check'), 0) END,
		CASE WHEN json_type(latest_result) = 'object' THEN COALESCE(json_extract(latest_result, '$.changed_since_last_check'), 0) END,
		COALESCE(json_extract(latest_result, '$.partial'), 0),
		(SELECT count(*) FROM search_shortlist WHERE search_id = saved_search_schedules.search_id AND dismissed = 0),
		`+schedulesPaused+`,
		CASE WHEN last_error = '' THEN COALESCE((
			SELECT json_group_array(json(value))
			FROM json_each(latest_result, '$.postings')
			WHERE json_extract(value, '$.schedule_change') IN ('new', 'updated')
		), '[]') ELSE '[]' END
		FROM saved_search_schedules ORDER BY search_id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []SavedSearchSchedule{}
	for rows.Next() {
		var row SavedSearchSchedule
		var changes string
		err := rows.Scan(&row.SearchID, &row.IntervalHours, &row.NextRunAt, &row.LastRunAt, &row.LastError, &row.RunningAt,
			&row.OfflineQueuedAt, &row.LatestNew, &row.LatestChanged, &row.LatestPartial, &row.Shortlisted, &row.Paused, &changes)
		if err != nil {
			return nil, mapErr(err)
		}
		if changes != "[]" {
			row.LatestChanges = json.RawMessage(changes)
		}
		out = append(out, row)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) SavedSearchSchedule(ctx context.Context, id int64) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `SELECT `+scheduleColumns+`, latest_result, `+schedulesPaused+`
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

// A manual check becomes due on the same queue as a scheduled check. A duplicate
// request while the lease is active reuses the current check.
func (s *Store) QueueSavedSearch(ctx context.Context, id int64, now time.Time) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `UPDATE saved_search_schedules
		SET next_run_at = MIN(next_run_at, CASE WHEN running_at IS NULL THEN ? ELSE next_run_at END)
		WHERE search_id = ? RETURNING `+scheduleColumns, now.UTC().Format(stampLayout), id), false)
}

// MarkSavedSearchOfflineQueued queues a search whose run found the app offline (round 5): the
// badge timestamp is set and the next check moves up to retryAt, so the search runs as soon as
// connectivity returns instead of waiting for the full interval. A sooner next_run_at is kept.
func (s *Store) MarkSavedSearchOfflineQueued(ctx context.Context, id int64, retryAt time.Time) error {
	at := retryAt.UTC().Format(stampLayout)
	_, err := s.db.ExecContext(ctx, `UPDATE saved_search_schedules
		SET offline_queued_at = ?, next_run_at = MIN(next_run_at, ?) WHERE search_id = ?`, at, at, id)
	return mapErr(err)
}

// ClearSavedSearchOfflineQueued clears the queued badge after a run succeeds.
func (s *Store) ClearSavedSearchOfflineQueued(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE saved_search_schedules SET offline_queued_at = NULL WHERE search_id = ?`, id)
	return mapErr(err)
}

const leaseTimeLayout = "2006-01-02T15:04:05.000000000Z"

// ClaimSavedSearch atomically leases one due check. Expired leases let a later
// process recover work interrupted by shutdown after the normal 75-second timeout.
func (s *Store) ClaimSavedSearch(ctx context.Context, now time.Time) (SavedSearchSchedule, error) {
	return scanSchedule(s.db.QueryRowContext(ctx, `UPDATE saved_search_schedules SET
		running_at = ?, next_run_at = strftime('%Y-%m-%dT%H:%M:%SZ', ?, '+' || interval_hours || ' hours')
		WHERE search_id = (SELECT search_id FROM saved_search_schedules
			WHERE NOT `+schedulesPaused+` AND ((running_at IS NULL AND next_run_at <= ?) OR running_at <= ?)
			ORDER BY next_run_at, search_id LIMIT 1) RETURNING `+scheduleColumns,
		now.UTC().Format(leaseTimeLayout), now.UTC().Format(stampLayout), now.UTC().Format(stampLayout),
		now.Add(-2*time.Minute).UTC().Format(leaseTimeLayout)), false)
}

type SavedSearchRun struct {
	FinishedAt  string `json:"finished_at"`
	Error       string `json:"error,omitempty"`
	NewCount    int    `json:"new_count"`
	Changed     int    `json:"changed_count"`
	Partial     bool   `json:"partial,omitempty"`
	Shortlisted int    `json:"shortlisted_count,omitempty"`
	// Saved counts the postings the search's auto-save rule intake (item 17).
	Saved int `json:"saved_count,omitempty"`
}

const savedSearchHistoryLimit = 12

func (s *Store) SavedSearchRuns(ctx context.Context, id int64) ([]SavedSearchRun, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT finished_at, error, new_count, changed_count, partial, shortlisted_count, saved_count
		FROM saved_search_runs WHERE search_id = ? ORDER BY id DESC LIMIT ?`, id, savedSearchHistoryLimit)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	runs := []SavedSearchRun{}
	for rows.Next() {
		var run SavedSearchRun
		if err := rows.Scan(&run.FinishedAt, &run.Error, &run.NewCount, &run.Changed, &run.Partial, &run.Shortlisted, &run.Saved); err != nil {
			return nil, mapErr(err)
		}
		runs = append(runs, run)
	}
	return runs, mapErr(rows.Err())
}

// FinishSavedSearchSchedule records one finished check. savedCount is how many
// postings the search's auto-save rule intake (item 17); zero when there is no rule.
func (s *Store) FinishSavedSearchSchedule(ctx context.Context, claim SavedSearchSchedule, now time.Time, snapshot json.RawMessage, failure string, savedCount int) error {
	return s.WithTx(ctx, func(tx *Store) error {
		finished := now.UTC().Format(stampLayout)
		raw := nullableSnapshot(snapshot)
		result, err := tx.db.ExecContext(ctx, `UPDATE saved_search_schedules SET last_run_at = ?, last_error = ?,
			latest_result = COALESCE(?, latest_result), running_at = NULL WHERE search_id = ? AND running_at = ?`,
			finished, failure, raw, claim.SearchID, claim.RunningAt)
		if err != nil {
			return mapErr(err)
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return mapErr(err)
		}
		shortlisted := 0
		if snapshot != nil && failure == "" {
			if err := tx.recordSearchObservations(ctx, claim.SearchID, snapshot, finished); err != nil {
				return err
			}
			shortlisted, err = tx.applySearchShortlist(ctx, claim.SearchID, snapshot, finished)
			if err != nil {
				return err
			}
		}
		_, err = tx.db.ExecContext(ctx, `INSERT INTO saved_search_runs (search_id, finished_at, error, new_count, changed_count, partial, shortlisted_count, saved_count)
			VALUES (?, ?, ?, COALESCE(json_extract(?, '$.new_since_last_check'), 0),
				COALESCE(json_extract(?, '$.changed_since_last_check'), 0), COALESCE(json_extract(?, '$.partial'), 0), ?, ?)`,
			claim.SearchID, finished, failure, raw, raw, raw, shortlisted, savedCount)
		if err != nil {
			return mapErr(err)
		}
		_, err = tx.db.ExecContext(ctx, `DELETE FROM saved_search_runs WHERE search_id = ? AND id NOT IN
			(SELECT id FROM saved_search_runs WHERE search_id = ? ORDER BY id DESC LIMIT ?)`,
			claim.SearchID, claim.SearchID, savedSearchHistoryLimit)
		return mapErr(err)
	})
}

func nullableSnapshot(snapshot json.RawMessage) any {
	if snapshot == nil {
		return nil
	}
	return string(snapshot)
}
