package api

import (
	"context"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 24: cross-search dedupe awareness. A posting key identifies one posting across
// saved searches; every finished run records the keys it saw in search_seen, and the
// search surfaces read them back to say "seen in N other searches" and hide postings a
// search already showed.
//
// The key is source/board/external_id, the same shape saved searches already keep in
// seen_keys_json. Postings without all three (community, catalog-less imports) fall back
// to the canonical posting identity the scheduler already uses.

func searchSeenKey(p connectors.Posting) string {
	if p.Source != "" && p.Board != "" && p.ExternalID != "" {
		return p.Source + "/" + p.Board + "/" + p.ExternalID
	}
	return p.Identity
}

// jobSeenKey rebuilds the same key from a saved job's columns. Jobs without a board
// identity (pasted and manual) can never match a search sighting, so they have none.
func jobSeenKey(j models.Job) string {
	if j.Source != "" && j.Board != nil && j.ExternalID != nil && *j.Board != "" && *j.ExternalID != "" {
		return j.Source + "/" + *j.Board + "/" + *j.ExternalID
	}
	return ""
}

// enrichSeen attaches seen-in-N-searches fields to postings. excludeSearchID drops one
// search's own rows, so that search's view counts only the other searches. A store
// failure here never breaks a search: the fields simply stay empty.
func (s *Server) enrichSeen(ctx context.Context, postings []connectors.Posting, excludeSearchID int64) {
	if len(postings) == 0 {
		return
	}
	keys := make([]string, 0, len(postings))
	for i := range postings {
		if key := searchSeenKey(postings[i]); key != "" {
			keys = append(keys, key)
		}
	}
	info, err := s.store.SearchSeenInfo(ctx, keys, excludeSearchID)
	if err != nil {
		return
	}
	for i := range postings {
		seen, ok := info[searchSeenKey(postings[i])]
		if !ok {
			continue
		}
		postings[i].SeenInSearches = seen.Count
		postings[i].SeenInSearchNames = seen.Names
		postings[i].FirstSeenAt = seen.FirstSeenAt
	}
}

// enrichSeenJobs does the same for saved jobs in a job list, keyed from their columns.
func (s *Server) enrichSeenJobs(ctx context.Context, jobs []models.Job) {
	if len(jobs) == 0 {
		return
	}
	keys := make([]string, 0, len(jobs))
	for i := range jobs {
		if key := jobSeenKey(jobs[i]); key != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return
	}
	info, err := s.store.SearchSeenInfo(ctx, keys, 0)
	if err != nil {
		return
	}
	for i := range jobs {
		seen, ok := info[jobSeenKey(jobs[i])]
		if !ok {
			continue
		}
		jobs[i].SeenInSearches = seen.Count
		jobs[i].SeenInSearchNames = seen.Names
		jobs[i].FirstSeenAt = seen.FirstSeenAt
	}
}
