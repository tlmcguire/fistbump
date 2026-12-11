package store

import (
	"context"
	"strings"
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

// WatchBoard makes the append and deduplication a single SQLite write.
func (s *Store) WatchBoard(ctx context.Context, board string) error {
	legacy := strings.TrimPrefix(board, "greenhouse:")
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, json_array(?))
		ON CONFLICT(key) DO UPDATE SET value = json_insert(settings.value, '$[#]', ?)
		WHERE NOT EXISTS (SELECT 1 FROM json_each(settings.value)
			WHERE lower(trim(json_each.value)) IN (?, ?))`, watchlistKey, board, board, board, legacy)
	return mapErr(err)
}
