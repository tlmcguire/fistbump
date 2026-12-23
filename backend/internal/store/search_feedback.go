package store

import (
	"context"
	"strings"
)

// Item 45: explicit relevance feedback on search results. A vote is one row per listing the
// person answered, keyed by the listing's stable identity, so the same listing keeps its vote
// across searches and launches. Votes only nudge the order of the next relevance search; they
// never hide a listing, and clearing a vote removes the row entirely. Everything stays local.

// SearchFeedback returns the person's relevance votes, keyed by posting identity: 1 for more like
// this, -1 for fewer. Listings without a vote are absent from the map, which is how the ranking
// knows to leave them alone.
func (s *Store) SearchFeedback(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT posting_key, polarity FROM search_feedback`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var polarity int
		if err := rows.Scan(&key, &polarity); err != nil {
			return nil, mapErr(err)
		}
		out[key] = polarity
	}
	return out, rows.Err()
}

// SetSearchFeedback records or replaces the person's vote on one listing. Polarity is 1 (more
// like this) or -1 (fewer); saying it again replaces the earlier answer. A key that is blank or
// far too long, or a polarity other than ±1, is refused rather than stored.
func (s *Store) SetSearchFeedback(ctx context.Context, key string, polarity int) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 200 || (polarity != 1 && polarity != -1) {
		return ErrInvalidInput
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO search_feedback (posting_key, polarity, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(posting_key) DO UPDATE SET polarity = excluded.polarity, updated_at = excluded.updated_at`,
		key, polarity, now())
	return mapErr(err)
}

// DeleteSearchFeedback clears the vote on one listing, so it ranks as if never voted on. Clearing
// a listing that was never voted on is not an error: the outcome the person asked for already holds.
func (s *Store) DeleteSearchFeedback(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 200 {
		return ErrInvalidInput
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM search_feedback WHERE posting_key = ?`, key)
	return mapErr(err)
}
