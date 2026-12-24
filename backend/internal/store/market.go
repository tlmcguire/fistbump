package store

import (
	"context"
	"database/sql"
	"time"
)

// MarketDemand returns new_count totals for saved_search_runs in the last 90
// days and the prior 90 days: the personal demand signal for item 41.
func (s *Store) MarketDemand(ctx context.Context) (recent, prior int64, err error) {
	now := time.Now()
	recent, err = s.sumRuns(ctx, now.AddDate(0, 0, -90), now)
	if err != nil {
		return 0, 0, err
	}
	prior, err = s.sumRuns(ctx, now.AddDate(0, 0, -180), now.AddDate(0, 0, -90))
	return recent, prior, err
}

func (s *Store) sumRuns(ctx context.Context, from, to time.Time) (int64, error) {
	var n sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(new_count), 0) FROM saved_search_runs WHERE error = '' AND finished_at >= ? AND finished_at < ?`,
		from.Format(time.RFC3339), to.Format(time.RFC3339)).Scan(&n)
	if err != nil {
		return 0, mapErr(err)
	}
	return n.Int64, nil
}

// SetMarketRefresh records the opt-in pack refresh flag (item 41, Phase 3).
func (s *Store) SetMarketRefresh(ctx context.Context, enabled bool) error {
	v := "off"
	if enabled {
		v = "on"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES ('market.refresh_enabled', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, v)
	return mapErr(err)
}
