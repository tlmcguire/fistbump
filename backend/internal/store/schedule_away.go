package store

import (
	"context"
	"encoding/json"
	"time"
)

// AwayMissed is one saved search that was due while the schedules were paused.
type AwayMissed struct {
	SearchID int64  `json:"search_id"`
	Name     string `json:"name"`
	Runs     int    `json:"runs"`
	DueSince string `json:"due_since"`
}

// AwaySummary is what the person missed while scheduled checks were paused (item 56).
type AwaySummary struct {
	ResumedAt string       `json:"resumed_at"`
	Missed    []AwayMissed `json:"missed"`
	TotalRuns int          `json:"total_runs"`
}

// RecordAwaySummary lists the checks that came due while paused (a search that was due once and then every
// interval since counts each of those runs) and stores the summary in search.schedules_away_summary for the
// app to show. Call it at the moment schedules resume, before the scheduler claims anything.
func (s *Store) RecordAwaySummary(ctx context.Context, now time.Time) (AwaySummary, error) {
	sum := AwaySummary{ResumedAt: now.UTC().Format(time.RFC3339), Missed: []AwayMissed{}}
	rows, err := s.db.QueryContext(ctx, `SELECT sc.search_id, ss.name, sc.interval_hours, sc.next_run_at
		FROM saved_search_schedules sc JOIN saved_searches ss ON ss.id = sc.search_id
		WHERE sc.running_at IS NULL AND sc.next_run_at <= ? ORDER BY sc.next_run_at, sc.search_id`, now.UTC().Format(stampLayout))
	if err != nil {
		return sum, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var m AwayMissed
		var hours int
		if err := rows.Scan(&m.SearchID, &m.Name, &hours, &m.DueSince); err != nil {
			return sum, mapErr(err)
		}
		m.Runs = 1
		if due, err := time.Parse(stampLayout, m.DueSince); err == nil && hours > 0 {
			m.Runs += int(now.Sub(due) / (time.Duration(hours) * time.Hour))
		}
		sum.TotalRuns += m.Runs
		sum.Missed = append(sum.Missed, m)
	}
	if err := rows.Err(); err != nil {
		return sum, mapErr(err)
	}
	if len(sum.Missed) == 0 {
		return sum, nil // nothing was missed; no summary to show
	}
	b, _ := json.Marshal(sum)
	_, err = s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('search.schedules_away_summary', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(b))
	return sum, mapErr(err)
}

// EndVacationIfDue turns the pause off once its resume date has come and records what was missed. It reports
// whether it did. The pause SQL already ignores a past date, so schedules never run early or late by a tick;
// this is what flips the toggle and writes the summary.
func (s *Store) EndVacationIfDue(ctx context.Context, now time.Time) (bool, error) {
	var due bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM settings WHERE key = 'search.schedules_paused' AND value = 'on')
		AND EXISTS (SELECT 1 FROM settings WHERE key = 'search.schedules_resume_on' AND value <> '' AND value <= date('now', 'localtime'))`).Scan(&due)
	if err != nil || !due {
		return false, mapErr(err)
	}
	if _, err := s.RecordAwaySummary(ctx, now); err != nil {
		return false, err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE settings SET value = CASE key WHEN 'search.schedules_paused' THEN 'off' ELSE '' END
		WHERE key IN ('search.schedules_paused', 'search.schedules_resume_on')`)
	return true, mapErr(err)
}
