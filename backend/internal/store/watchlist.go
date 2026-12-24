package store

import (
	"context"
	"strings"
	"time"
)

const watchlistKey = "connectors.custom_boards"

func (s *Store) WatchlistedBoards(ctx context.Context) ([]string, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	boards, _ := settings[watchlistKey].([]string)
	if boards == nil {
		boards = []string{}
	}
	return boards, nil
}

// QuietEntry is one watchlisted board's posting activity (item 109).
type QuietEntry struct {
	Board         string  `json:"board"`
	CompanyName   string  `json:"company_name,omitempty"`
	LastPostingAt *string `json:"last_posting_at,omitempty"` // newest searched_at among its jobs; nil if none seen
	QuietDays     *int    `json:"quiet_days,omitempty"`      // whole days since the last posting; nil if none seen
	Quiet         bool    `json:"quiet"`                     // no posting seen, or quiet for thresholdDays or more
}

// QuietWatchlist reports, for every watchlisted board, the newest posting seen locally
// and whether it has been quiet for at least thresholdDays as of now. No external call
// is made: the dates come from jobs already fetched by the shipped connectors.
func (s *Store) QuietWatchlist(ctx context.Context, now time.Time, thresholdDays int) ([]QuietEntry, error) {
	boards, err := s.WatchlistedBoards(ctx)
	if err != nil {
		return nil, err
	}
	out := []QuietEntry{}
	seen := map[string]bool{}
	for _, entry := range boards {
		entry = strings.TrimSpace(entry)
		if entry == "" || seen[entry] {
			continue
		}
		seen[entry] = true
		token := entry
		if i := strings.Index(entry, ":"); i >= 0 {
			token = entry[i+1:]
		}
		var last, company string
		err := s.db.QueryRowContext(ctx,
			`SELECT coalesce(searched_at, ''), coalesce(company_name, '')
			 FROM jobs WHERE board = ? OR board = ? ORDER BY searched_at DESC LIMIT 1`, token, entry).
			Scan(&last, &company)
		e := QuietEntry{Board: entry, CompanyName: company}
		if err == nil && last != "" {
			e.LastPostingAt = &last
			if t, perr := time.Parse(time.RFC3339, last); perr == nil {
				days := int(now.Sub(t).Hours() / 24)
				e.QuietDays = &days
				e.Quiet = days >= thresholdDays
			}
		} else {
			e.Quiet = true // nothing seen locally for a watched board
		}
		out = append(out, e)
	}
	return out, nil
}

// WatchBoard makes the append and deduplication a single SQLite write.
func (s *Store) WatchBoard(ctx context.Context, board string) error {
	legacy := strings.TrimPrefix(board, "greenhouse:")
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, json_array(?))
		ON CONFLICT(key) DO UPDATE SET value = json_insert(settings.value, '$[#]', ?)
		WHERE NOT EXISTS (SELECT 1 FROM json_each(settings.value)
			WHERE lower(trim(json_each.value)) IN (?, ?))`, watchlistKey, board, board, board, legacy)
	return mapErr(err)
}
