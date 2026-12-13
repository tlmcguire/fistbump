package store

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

const observationLimit = 1000

// SearchPostingFacts serializes fields whose change matters between searches.
// Exclude ranking signals and freshness timestamps that can change on every fetch.
func SearchPostingFacts(p connectors.Posting) string {
	data, _ := json.Marshal(struct {
		Title, Company, Location, WorkMode, Employment, Clearance, CloseDate string
		PayMin, PayMax                                                       int
	}{
		p.PositionTitle, p.CompanyName, p.Location, p.WorkMode, p.EmploymentType, p.Clearance, p.CloseDate,
		p.PayMin, p.PayMax,
	})
	return string(data)
}

func (s *Store) SearchObservedFacts(ctx context.Context, searchID int64, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, 1, len(ids)+1)
	args[0] = searchID
	for _, id := range ids {
		args = append(args, id)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := s.db.QueryContext(ctx, `SELECT identity, facts FROM saved_search_observations
		WHERE search_id = ? AND identity IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, facts string
		if err := rows.Scan(&id, &facts); err != nil {
			return nil, mapErr(err)
		}
		out[id] = facts
	}
	return out, mapErr(rows.Err())
}

// The caller has already checked the scheduler lease and holds the completion transaction.
func (s *Store) recordSearchObservations(ctx context.Context, searchID int64, snapshot json.RawMessage, stamp string) error {
	var result connectors.SearchResult
	if err := json.Unmarshal(snapshot, &result); err != nil {
		return err
	}
	for _, posting := range result.Postings {
		if posting.Identity == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO saved_search_observations (search_id, identity, facts, observed_at)
			VALUES (?, ?, ?, ?) ON CONFLICT(search_id, identity) DO UPDATE SET facts = excluded.facts, observed_at = excluded.observed_at`,
			searchID, posting.Identity, SearchPostingFacts(posting), stamp); err != nil {
			return mapErr(err)
		}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM saved_search_observations WHERE search_id = ? AND identity NOT IN (
		SELECT identity FROM saved_search_observations WHERE search_id = ? ORDER BY observed_at DESC, identity LIMIT ?
	)`, searchID, searchID, observationLimit)
	return mapErr(err)
}
