package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CatalogHit is one catalog listing the FTS5 index matched, with its BM25 rank (smaller is
// better). It carries enough to rebuild a connectors.Posting without another read.
type CatalogHit struct {
	ListingID  int64
	Title      string
	Company    string
	Location   string
	ListingURL string
	WorkMode   string
	Rank       float64
}

// EnsureListingIndex rebuilds listing_index from catalog_listings when the catalog changed
// since the last sync, keeping only listings imported within the last ttlDays days. The index
// is derived data, so a rebuild is always safe: it deletes every row and reinserts the recent
// ones in one transaction. Returns whether a rebuild ran.
func (s *Store) EnsureListingIndex(ctx context.Context, ttlDays int) (bool, error) {
	var count, maxID int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM catalog_listings`).Scan(&count, &maxID); err != nil {
		return false, fmt.Errorf("catalog state: %w", err)
	}
	var rows, syncedMax int64
	err := s.db.QueryRowContext(ctx, `SELECT row_count, max_id FROM listing_index_sync WHERE id = 1`).Scan(&rows, &syncedMax)
	if err == nil && rows == count && syncedMax == maxID {
		return false, nil // the index already matches the catalog
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("index sync state: %w", err)
	}
	err = s.WithTx(ctx, func(tx *Store) error {
		cutoff := time.Now().UTC().Add(-time.Duration(ttlDays) * 24 * time.Hour).Format(stampLayout)
		if _, err := tx.db.ExecContext(ctx, `DELETE FROM listing_index`); err != nil {
			return err
		}
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO listing_index (title, company, location, listing_url, work_mode, listing_id, imported_at)
			SELECT position_title, company_name, location, listing_url, work_mode, id, imported_at
			FROM catalog_listings WHERE imported_at >= ?`, cutoff); err != nil {
			return err
		}
		now := time.Now().UTC().Format(stampLayout)
		_, err := tx.db.ExecContext(ctx, `INSERT INTO listing_index_sync (id, row_count, max_id, synced_at) VALUES (1, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
			  row_count = excluded.row_count, max_id = excluded.max_id, synced_at = excluded.synced_at`,
			count, maxID, now)
		return err
	})
	if err != nil {
		return false, fmt.Errorf("rebuild listing index: %w", err)
	}
	return true, nil
}

// ListingIndexSearch returns up to limit catalog listings whose title, company or location
// match the FTS5 query, best BM25 rank first. The match expression is built by the caller from
// validated words; a malformed expression returns an error, never a partial result.
func (s *Store) ListingIndexSearch(ctx context.Context, match string, limit int) ([]CatalogHit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT listing_id, title, company, location, listing_url, work_mode, bm25(listing_index)
		FROM listing_index WHERE listing_index MATCH ? ORDER BY rank LIMIT ?`, match, limit)
	if err != nil {
		return nil, fmt.Errorf("search listing index: %w", err)
	}
	defer rows.Close()
	var hits []CatalogHit
	for rows.Next() {
		var h CatalogHit
		if err := rows.Scan(&h.ListingID, &h.Title, &h.Company, &h.Location, &h.ListingURL, &h.WorkMode, &h.Rank); err != nil {
			return nil, fmt.Errorf("read listing index hit: %w", err)
		}
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// ClearListingIndex empties the search index and forgets its sync state, so the next search rebuilds it from the
// catalog. The index is derived data: the catalog listings it was built from are not touched.
func (s *Store) ClearListingIndex(ctx context.Context) error {
	return s.WithTx(ctx, func(tx *Store) error {
		if _, err := tx.db.ExecContext(ctx, `DELETE FROM listing_index`); err != nil {
			return err
		}
		_, err := tx.db.ExecContext(ctx, `DELETE FROM listing_index_sync`)
		return err
	})
}
