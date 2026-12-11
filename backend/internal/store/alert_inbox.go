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
