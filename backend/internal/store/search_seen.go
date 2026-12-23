package store

import (
	"context"
	"strings"
	"time"
)

// SeenInfo is what one posting key means across saved searches: how many of them have
// seen it, which ones, and when it was first spotted.
type SeenInfo struct {
	Count       int
	Names       []string
	FirstSeenAt string
}

// RecordSearchSeen upserts one finished run's posting keys for a saved search. The first
// sighting keeps its timestamp; later runs only move last_seen_at. Callers pass the run
// time so tests can observe both stamps.
func (s *Store) RecordSearchSeen(ctx context.Context, searchID int64, keys []string, at time.Time) error {
	stamp := at.UTC().Format(stampLayout)
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO search_seen (search_id, posting_key, first_seen_at, last_seen_at)
			VALUES (?, ?, ?, ?) ON CONFLICT(search_id, posting_key)
			DO UPDATE SET last_seen_at = excluded.last_seen_at`, searchID, key, stamp, stamp); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// SearchSeenInfo answers, for a set of posting keys, which saved searches have seen them.
// excludeSearchID drops one search's own rows, so the view for that search counts "other"
// searches. Keys with no sightings are absent from the map.
func (s *Store) SearchSeenInfo(ctx context.Context, keys []string, excludeSearchID int64) (map[string]SeenInfo, error) {
	out := map[string]SeenInfo{}
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(keys)+1)
	args = append(args, excludeSearchID)
	for _, key := range keys {
		args = append(args, key)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	query := `SELECT ss.posting_key, s.name, ss.first_seen_at FROM search_seen ss
		JOIN saved_searches s ON s.id = ss.search_id
		WHERE ss.search_id != ? AND ss.posting_key IN (` + placeholders + `)`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, name, first string
		if err := rows.Scan(&key, &name, &first); err != nil {
			return nil, mapErr(err)
		}
		info := out[key]
		info.Count++
		info.Names = append(info.Names, name)
		if info.FirstSeenAt == "" || first < info.FirstSeenAt {
			info.FirstSeenAt = first
		}
		out[key] = info
	}
	return out, mapErr(rows.Err())
}

// SearchSeenCount reports how many rows a saved search has recorded; tests and the GC use it.
func (s *Store) SearchSeenCount(ctx context.Context, searchID int64) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_seen WHERE search_id = ?`, searchID).Scan(&n); err != nil {
		return 0, mapErr(err)
	}
	return n, nil
}

// SearchSeenKeys returns every posting key a saved search has recorded, except the rows of
// excludeSearchID (0 excludes nothing), as one set. Item 82's hide-seen filter reads it once
// per request, so hiding never costs a lookup per posting.
func (s *Store) SearchSeenKeys(ctx context.Context, excludeSearchID int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT posting_key FROM search_seen WHERE search_id != ?`, excludeSearchID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, mapErr(err)
		}
		out[key] = true
	}
	return out, mapErr(rows.Err())
}

// SavedJobRef is the part of a saved job a search needs to recognise its posting.
type SavedJobRef struct {
	ID         int64
	Source     string
	Board      string
	ExternalID string
	ListingURL string
}

// SavedJobRefs lists the jobs that count as saved: every job outside the Trash, archived ones
// included, oldest first so the earliest save wins when two rows share a posting.
func (s *Store) SavedJobRefs(ctx context.Context) ([]SavedJobRef, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(connector_source, source), COALESCE(board, ''),
		COALESCE(external_id, ''), COALESCE(listing_url, '') FROM jobs WHERE trashed_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var out []SavedJobRef
	for rows.Next() {
		var r SavedJobRef
		if err := rows.Scan(&r.ID, &r.Source, &r.Board, &r.ExternalID, &r.ListingURL); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, r)
	}
	return out, mapErr(rows.Err())
}
