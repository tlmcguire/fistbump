package store

import (
	"context"
	"time"
)

func (s *Store) AdjacentDemand(ctx context.Context) (recent, prior int64, err error) {
	now := time.Now()
	recent, err = s.sumRuns(ctx, now.AddDate(0, 0, -90), now)
	if err != nil {
		return 0, 0, err
	}
	prior, err = s.sumRuns(ctx, now.AddDate(0, 0, -180), now.AddDate(0, 0, -90))
	return recent, prior, err
}

func (s *Store) sumRuns(ctx context.Context, from, to time.Time) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(new_count), 0) FROM saved_search_runs WHERE error = '' AND finished_at >= ? AND finished_at < ?`, from.Format(time.RFC3339), to.Format(time.RFC3339)).Scan(&n)
	return n, mapErr(err)
}

func (s *Store) SetSuggestionMute(ctx context.Context, soc, kind string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO suggestion_mutes (soc, kind, created_at) VALUES (?, ?, ?)`, soc, kind, time.Now().Format(time.RFC3339))
	return mapErr(err)
}

func (s *Store) SuggestionMuted(ctx context.Context, soc string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM suggestion_mutes WHERE soc = ? AND (kind = 'mute' OR (kind = 'not_now' AND (muted_until = '' OR muted_until > ?)))`, soc, time.Now().Format(time.RFC3339)).Scan(&n)
	return n > 0, mapErr(err)
}

func (s *Store) LastAdjacentNudge(ctx context.Context) (time.Time, error) {
	var ts string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(created_at), '') FROM suggestion_mutes WHERE kind = 'not_now'`).Scan(&ts)
	if err != nil || ts == "" {
		return time.Time{}, mapErr(err)
	}
	return time.Parse(time.RFC3339, ts)
}

func (s *Store) AdjacentFitMatches(ctx context.Context, titles []string) (int, int64, error) {
	var n int
	var pay int64
	for _, title := range titles {
		var cnt int
		var p int64
		err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(pay_min), 0) FROM jobs WHERE position_title LIKE ?`, "%"+title+"%").Scan(&cnt, &p)
		if err != nil {
			return 0, 0, mapErr(err)
		}
		n += cnt
		if p > pay {
			pay = p
		}
	}
	return n, pay, nil
}
