package store

import "context"

type AlertInboxJob struct {
	ID         int64  `json:"id"`
	Source     string `json:"source"`
	ListingURL string `json:"listing_url"`
	ReceivedAt string `json:"received_at"`
}

func (s *Store) RecordAlertMessage(ctx context.Context, digest string, items []AlertInboxJob) error {
	return s.WithTx(ctx, func(tx *Store) error {
		result, err := tx.db.ExecContext(ctx, `INSERT INTO consumed_alert_messages (digest, scanned_at)
			VALUES (?, ?) ON CONFLICT DO NOTHING`, digest, now())
		if err != nil {
			return mapErr(err)
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			return mapErr(err)
		}
		for _, item := range items {
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO job_alert_inbox (provider, listing_url, received_at)
				VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, item.Source, item.ListingURL, now()); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

func (s *Store) AlertInboxJobs(ctx context.Context, before int64) ([]AlertInboxJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, provider, listing_url, received_at
		FROM job_alert_inbox WHERE dismissed_at IS NULL AND (? = 0 OR id < ?) ORDER BY id DESC LIMIT 51`, before, before)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []AlertInboxJob{}
	for rows.Next() {
		var item AlertInboxJob
		if err := rows.Scan(&item.ID, &item.Source, &item.ListingURL, &item.ReceivedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, item)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) DismissAlertInboxJob(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE job_alert_inbox SET dismissed_at = ? WHERE id = ? AND dismissed_at IS NULL`, now(), id)
	return mapErr(err)
}

func (s *Store) AlertDuplicate(ctx context.Context, url string) (title, company string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT position_title, company_name FROM catalog_listings WHERE listing_url = ?`, url).
		Scan(&title, &company)
	return title, company, mapErr(err)
}

// ImportAlertListings preserves a previous listing and adds selected records to the
// collection together. If the collection disappeared the import rolls back.
func (s *Store) ImportAlertListings(ctx context.Context, collectionID int64, listings []CatalogListing) (int, error) {
	var added int
	err := s.WithTx(ctx, func(tx *Store) error {
		ids := make([]int64, 0, len(listings))
		for _, listing := range listings {
			result, err := tx.db.ExecContext(ctx, `INSERT INTO catalog_listings
				(listing_url, company_name, position_title, location, work_mode, raw_text, imported_at, discovery_source)
				VALUES (?, ?, ?, '', '', '', ?, ?) ON CONFLICT(listing_url) DO NOTHING`,
				listing.ListingURL, listing.CompanyName, listing.PositionTitle, now(), listing.DiscoverySource)
			if err != nil {
				return mapErr(err)
			}
			count, err := result.RowsAffected()
			if err != nil {
				return mapErr(err)
			}
			added += int(count)
			if collectionID > 0 {
				var id int64
				if err := tx.db.QueryRowContext(ctx, `SELECT id FROM catalog_listings WHERE listing_url = ?`, listing.ListingURL).Scan(&id); err != nil {
					return mapErr(err)
				}
				ids = append(ids, id)
			}
		}
		if collectionID > 0 {
			_, err := tx.ChangeCollectionMembers(ctx, collectionID, ids, true)
			return err
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}
