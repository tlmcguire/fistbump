package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 68: posting lifecycle signals. Every search that returns a posting records a
// sighting here; a complete saved-search check that no longer returns a posting it had
// marks it vanished. The signals are read back from these rows, deterministically, with
// no request of their own.

const (
	// RepostGap is how long a posting must go unseen before turning up again counts as a
	// repost. Shorter gaps are ordinary churn between checks.
	RepostGap = 21 * 24 * time.Hour
	// LongLiveDays is how long a posting must have been seen live before it may be a ghost job.
	LongLiveDays = 90
	// RequirementsChangedWindow is how long "requirements changed" stays a signal.
	RequirementsChangedWindow = 30 * 24 * time.Hour
)

// PostingSighting is one posting as one search returned it.
type PostingSighting struct {
	Key         string // the item 24 posting key
	RoleKey     string // lower(company|title|location), "" when any part is unknown
	ContentHash string // hash of the parsed requirements, "" when the text was not available
}

// RoleKey normalizes the parts that name a role, so the same job under a new ID matches.
func RoleKey(company, title, location string) string {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }
	c, t := norm(company), norm(title)
	if c == "" || t == "" {
		return ""
	}
	return c + "|" + t + "|" + norm(location)
}

// lifecycleRow is one posting_lifecycle row.
type lifecycleRow struct {
	firstSeen, lastSeen, hash         string
	changedAt, repostedAt, vanishedAt sql.NullString
	repostCount                       int
}

func (s *Store) lifecycleRow(ctx context.Context, key string) (lifecycleRow, bool, error) {
	var r lifecycleRow
	err := s.db.QueryRowContext(ctx, `SELECT first_seen_at, last_seen_at, content_hash, requirements_changed_at,
		reposted_at, vanished_at, repost_count FROM posting_lifecycle WHERE posting_key = ?`, key).
		Scan(&r.firstSeen, &r.lastSeen, &r.hash, &r.changedAt, &r.repostedAt, &r.vanishedAt, &r.repostCount)
	if err == sql.ErrNoRows {
		return r, false, nil
	}
	return r, err == nil, mapErr(err)
}

// RecordPostingSightings records what one search returned, at one time, in one transaction.
//
//   - A new key starts its history, unless another key with the same role vanished or went
//     unseen for RepostGap: then it is that role reposted under a new ID, and inherits the
//     role's first sighting so its age counts from the original.
//   - A known key that had vanished, or went unseen for RepostGap, is reposted.
//   - A known key whose requirements hash differs from the last one changed its requirements.
func (s *Store) RecordPostingSightings(ctx context.Context, sightings []PostingSighting, at time.Time) error {
	if len(sightings) == 0 {
		return nil
	}
	stamp := at.UTC().Format(stampLayout)
	gapCutoff := at.Add(-RepostGap).UTC().Format(stampLayout)
	return s.WithTx(ctx, func(tx *Store) error {
		for _, seen := range sightings {
			if strings.TrimSpace(seen.Key) == "" {
				continue
			}
			row, found, err := tx.lifecycleRow(ctx, seen.Key)
			if err != nil {
				return err
			}
			if !found {
				if err := tx.insertSighting(ctx, seen, stamp, gapCutoff); err != nil {
					return err
				}
				continue
			}
			if row.lastSeen > stamp {
				continue // a later sighting is already recorded
			}
			reposted := row.vanishedAt.Valid || row.lastSeen < gapCutoff
			changed := seen.ContentHash != "" && row.hash != "" && seen.ContentHash != row.hash
			hash := row.hash
			if seen.ContentHash != "" {
				hash = seen.ContentHash
			}
			role := seen.RoleKey
			if _, err := tx.db.ExecContext(ctx, `UPDATE posting_lifecycle SET last_seen_at = ?, content_hash = ?,
				role_key = CASE WHEN ? <> '' THEN ? ELSE role_key END,
				requirements_changed_at = CASE WHEN ? THEN ? ELSE requirements_changed_at END,
				reposted_at = CASE WHEN ? THEN ? ELSE reposted_at END,
				repost_count = repost_count + CASE WHEN ? THEN 1 ELSE 0 END,
				vanished_at = NULL
				WHERE posting_key = ?`,
				stamp, hash, role, role, changed, stamp, reposted, stamp, reposted, seen.Key); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

func (s *Store) insertSighting(ctx context.Context, seen PostingSighting, stamp, gapCutoff string) error {
	first := stamp
	var repostedAt any
	reposts := 0
	if seen.RoleKey != "" {
		var earliest sql.NullString
		var gone int
		// Several requisitions can share a role, so only a role whose other keys have
		// vanished or gone quiet counts as reposted.
		if err := s.db.QueryRowContext(ctx, `SELECT MIN(first_seen_at),
			COALESCE(SUM(CASE WHEN vanished_at IS NOT NULL OR last_seen_at < ? THEN 1 ELSE 0 END), 0),
			COALESCE(MAX(repost_count), 0)
			FROM posting_lifecycle WHERE role_key = ? AND posting_key <> ?`, gapCutoff, seen.RoleKey, seen.Key).
			Scan(&earliest, &gone, &reposts); err != nil {
			return mapErr(err)
		}
		if gone > 0 && earliest.Valid {
			first, repostedAt, reposts = earliest.String, stamp, reposts+1
		} else {
			reposts = 0
		}
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO posting_lifecycle (posting_key, role_key, first_seen_at, last_seen_at,
		content_hash, reposted_at, repost_count) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		seen.Key, seen.RoleKey, first, stamp, seen.ContentHash, repostedAt, reposts)
	return mapErr(err)
}

// MarkPostingsVanished marks keys a complete check no longer returned. A key some search
// saw at or after since (the check's start) is left alone: it is still listed somewhere.
func (s *Store) MarkPostingsVanished(ctx context.Context, keys []string, since, at time.Time) error {
	if len(keys) == 0 {
		return nil
	}
	stamp := at.UTC().Format(stampLayout)
	args := []any{stamp, since.UTC().Format(stampLayout)}
	for _, key := range keys {
		args = append(args, key)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")
	_, err := s.db.ExecContext(ctx, `UPDATE posting_lifecycle SET vanished_at = ?
		WHERE vanished_at IS NULL AND last_seen_at < ? AND posting_key IN (`+placeholders+`)`, args...)
	return mapErr(err)
}

// PostingLifecycles returns the lifecycle of each key that has any signal at now. Keys
// with no history, or none that applies, are absent from the map.
func (s *Store) PostingLifecycles(ctx context.Context, keys []string, now time.Time) (map[string]models.PostingLifecycle, error) {
	out := map[string]models.PostingLifecycle{}
	unique := make([]any, 0, len(keys))
	seen := map[string]bool{}
	for _, key := range keys {
		if key != "" && !seen[key] {
			seen[key] = true
			unique = append(unique, key)
		}
	}
	if len(unique) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(unique)), ",")
	rows, err := s.db.QueryContext(ctx, `SELECT posting_key, first_seen_at, last_seen_at, content_hash,
		requirements_changed_at, reposted_at, vanished_at, repost_count
		FROM posting_lifecycle WHERE posting_key IN (`+placeholders+`)`, unique...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var r lifecycleRow
		if err := rows.Scan(&key, &r.firstSeen, &r.lastSeen, &r.hash, &r.changedAt, &r.repostedAt, &r.vanishedAt, &r.repostCount); err != nil {
			return nil, mapErr(err)
		}
		if life := lifecycleSignals(r, now); len(life.Signals) > 0 {
			out[key] = life
		}
	}
	return out, mapErr(rows.Err())
}

// lifecycleSignals works out which signals a row carries at now.
func lifecycleSignals(r lifecycleRow, now time.Time) models.PostingLifecycle {
	life := models.PostingLifecycle{Signals: []string{}, FirstSeenAt: r.firstSeen, LastSeenAt: r.lastSeen,
		RepostCount: r.repostCount}
	first, err1 := time.Parse(stampLayout, r.firstSeen)
	last, err2 := time.Parse(stampLayout, r.lastSeen)
	if err1 == nil && err2 == nil && !last.Before(first) {
		life.LiveDays = int(last.Sub(first) / (24 * time.Hour))
	}
	if r.repostedAt.Valid {
		life.RepostedAt = r.repostedAt.String
		life.Signals = append(life.Signals, models.SignalReposted)
	}
	if life.LiveDays >= LongLiveDays && !r.vanishedAt.Valid {
		life.Signals = append(life.Signals, models.SignalLongLive)
	}
	if r.changedAt.Valid {
		if at, err := time.Parse(stampLayout, r.changedAt.String); err == nil && now.Sub(at) <= RequirementsChangedWindow {
			life.RequirementsChangedAt = r.changedAt.String
			life.Signals = append(life.Signals, models.SignalRequirementsChanged)
		}
	}
	if r.vanishedAt.Valid {
		life.VanishedAt = r.vanishedAt.String
		life.Signals = append(life.Signals, models.SignalVanished)
	}
	return life
}
