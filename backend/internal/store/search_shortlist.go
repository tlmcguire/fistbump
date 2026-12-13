package store

import (
	"context"
	"encoding/json"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

type SearchShortlistRule struct {
	MinimumPay int    `json:"minimum_pay"`
	MinimumFit int    `json:"minimum_fit"`
	WorkMode   string `json:"work_mode"`
	Clearance  string `json:"clearance"`
}

type SearchShortlistPreview struct {
	HasResults bool                 `json:"has_results"`
	Additions  []connectors.Posting `json:"additions"`
	Excluded   int                  `json:"excluded"`
	Seen       int                  `json:"seen"`
	Partial    bool                 `json:"partial"`
}

func (s *Store) SearchShortlistRule(ctx context.Context, id int64) (*SearchShortlistRule, error) {
	var raw string
	if err := s.db.QueryRowContext(ctx, `SELECT shortlist_rule FROM saved_search_schedules WHERE search_id = ?`, id).Scan(&raw); err != nil {
		return nil, mapErr(err)
	}
	var rule *SearchShortlistRule
	err := json.Unmarshal([]byte(raw), &rule)
	return rule, err
}

func (s *Store) SetSearchShortlistRule(ctx context.Context, id int64, rule *SearchShortlistRule) error {
	raw, err := json.Marshal(rule)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE saved_search_schedules SET shortlist_rule = ? WHERE search_id = ?`, string(raw), id)
	if err != nil {
		return mapErr(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return mapErr(err)
}

func (s *Store) PreviewSearchShortlist(ctx context.Context, id int64, rule SearchShortlistRule) (SearchShortlistPreview, error) {
	schedule, err := s.SavedSearchSchedule(ctx, id)
	if err != nil {
		return SearchShortlistPreview{}, err
	}
	return s.shortlistAdditions(ctx, id, schedule.LatestResult, rule)
}

func (s *Store) shortlistAdditions(ctx context.Context, id int64, snapshot json.RawMessage, rule SearchShortlistRule) (SearchShortlistPreview, error) {
	out := SearchShortlistPreview{Additions: []connectors.Posting{}}
	if len(snapshot) == 0 || string(snapshot) == "null" {
		return out, nil
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(snapshot, &result); err != nil {
		return out, err
	}
	out.HasResults, out.Partial = true, result.Partial || result.HasMore
	known := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT identity FROM search_shortlist WHERE search_id = ?`, id)
	if err != nil {
		return out, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var identity string
		if err := rows.Scan(&identity); err != nil {
			return out, mapErr(err)
		}
		known[identity] = true
	}
	if err := rows.Err(); err != nil {
		return out, mapErr(err)
	}
	for _, p := range result.Postings {
		if p.Identity == "" || p.VerificationStatus == "closed" ||
			(rule.MinimumPay > 0 && p.PayMin < rule.MinimumPay) ||
			(rule.MinimumFit > 0 && (p.Fit == nil || p.Fit.Percent < rule.MinimumFit)) ||
			(rule.WorkMode != "" && p.WorkMode != rule.WorkMode) ||
			(rule.Clearance != "" && p.Clearance != rule.Clearance) {
			out.Excluded++
			continue
		}
		if known[p.Identity] {
			out.Seen++
			continue
		}
		known[p.Identity] = true
		out.Additions = append(out.Additions, p)
	}
	return out, nil
}

// applySearchShortlist runs inside the schedule completion transaction. Reading the
// rule there prevents a disabled rule from writing when an in-flight check finishes.
func (s *Store) applySearchShortlist(ctx context.Context, id int64, snapshot json.RawMessage, stamp string) (int, error) {
	rule, err := s.SearchShortlistRule(ctx, id)
	if err != nil || rule == nil {
		return 0, err
	}
	preview, err := s.shortlistAdditions(ctx, id, snapshot, *rule)
	if err != nil {
		return 0, err
	}
	for _, posting := range preview.Additions {
		posting.RawText = ""
		raw, err := json.Marshal(posting)
		if err != nil {
			return 0, err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO search_shortlist (search_id, identity, posting_json, added_at)
			VALUES (?, ?, ?, ?)`, id, posting.Identity, string(raw), stamp); err != nil {
			return 0, mapErr(err)
		}
	}
	return len(preview.Additions), nil
}

type SearchShortlistEntry struct {
	Posting   connectors.Posting `json:"posting"`
	AddedAt   string             `json:"added_at"`
	Dismissed bool               `json:"dismissed,omitempty"`
}

func (s *Store) SearchShortlist(ctx context.Context, id int64) ([]SearchShortlistEntry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT posting_json, added_at, dismissed FROM search_shortlist
		WHERE search_id = ? ORDER BY added_at DESC, identity LIMIT 100`, id)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []SearchShortlistEntry{}
	for rows.Next() {
		var entry SearchShortlistEntry
		var raw string
		if err := rows.Scan(&raw, &entry.AddedAt, &entry.Dismissed); err != nil {
			return nil, mapErr(err)
		}
		if err := json.Unmarshal([]byte(raw), &entry.Posting); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) SetShortlistDismissed(ctx context.Context, id int64, identity string, dismissed bool) error {
	result, err := s.db.ExecContext(ctx, `UPDATE search_shortlist SET dismissed = ? WHERE search_id = ? AND identity = ?`, dismissed, id, identity)
	if err != nil {
		return mapErr(err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return mapErr(err)
}
