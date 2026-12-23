package api

import (
	"context"
	"sync"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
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

// Item 82: hide jobs the person has already saved or seen. Both filters are opt-in. One request
// loads the saved-job references and the seen keys once, then every posting is a map lookup.

type postingHider struct {
	mu          sync.Mutex
	saved       map[string]int64 // posting key or canonical link -> saved job id
	seen        map[string]bool
	hideSaved   bool
	hideSeen    bool
	hiddenSaved map[string]bool
	hiddenSeen  map[string]bool
}

// postingKeys returns the seen key and the other identities a posting is known by.
func postingKeys(p connectors.Posting) (seen string, ids []string) {
	if p.Source == "" {
		p.Source = "greenhouse"
	}
	if p.Identity == "" {
		p.Identity = postingIdentity(p)
	}
	seen = searchSeenKey(p)
	ids = append(ids, seen)
	for _, link := range []string{p.ListingURL, p.ApplyURL} {
		if id := postingLinkIdentity(link); id != "" {
			ids = append(ids, id)
		}
	}
	return seen, ids
}

func savedJobLookup(refs []store.SavedJobRef) map[string]int64 {
	out := make(map[string]int64, len(refs)*2)
	add := func(key string, id int64) {
		if _, ok := out[key]; key != "" && !ok {
			out[key] = id
		}
	}
	for _, r := range refs {
		if r.Source != "" && r.Board != "" && r.ExternalID != "" {
			add(r.Source+"/"+r.Board+"/"+r.ExternalID, r.ID)
		}
		if r.ListingURL != "" {
			add(postingLinkIdentity(r.ListingURL), r.ID)
		}
	}
	return out
}

func (h *postingHider) savedID(ids []string) int64 {
	for _, id := range ids {
		if job, ok := h.saved[id]; ok {
			return job
		}
	}
	return 0
}

// hide reports whether p is dropped, and counts each distinct hidden posting once even when
// several sources of a combined search return it.
func (h *postingHider) hide(p connectors.Posting) bool {
	seen, ids := postingKeys(p)
	if h.hideSaved && h.savedID(ids) != 0 {
		h.mu.Lock()
		h.hiddenSaved[seen] = true
		h.mu.Unlock()
		return true
	}
	if h.hideSeen && h.seen[seen] {
		h.mu.Lock()
		h.hiddenSeen[seen] = true
		h.mu.Unlock()
		return true
	}
	return false
}

// installHider sets q.Hide when the query asks to hide saved or seen postings. A store failure
// leaves the filter off rather than failing the search, like the other seen enrichments.
func (s *Server) installHider(ctx context.Context, q *connectors.Query) *postingHider {
	if !q.HideSaved && !q.HideSeen {
		return nil
	}
	h := &postingHider{hideSaved: q.HideSaved, hideSeen: q.HideSeen, hiddenSaved: map[string]bool{}, hiddenSeen: map[string]bool{}}
	if q.HideSaved {
		refs, err := s.store.SavedJobRefs(ctx)
		if err != nil {
			h.hideSaved = false
		}
		h.saved = savedJobLookup(refs)
	}
	if q.HideSeen {
		keys, err := s.store.SearchSeenKeys(ctx, q.SearchID)
		if err != nil {
			h.hideSeen = false
		}
		h.seen = keys
	}
	q.Hide = h.hide
	return h
}

// markSaved sets saved_job_id on every posting that matches a saved job: one lookup per page.
func (s *Server) markSaved(ctx context.Context, postings []connectors.Posting) {
	if len(postings) == 0 {
		return
	}
	refs, err := s.store.SavedJobRefs(ctx)
	if err != nil || len(refs) == 0 {
		return
	}
	h := &postingHider{saved: savedJobLookup(refs)}
	for i := range postings {
		_, ids := postingKeys(postings[i])
		postings[i].SavedJobID = h.savedID(ids)
	}
}
