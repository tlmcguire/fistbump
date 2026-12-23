package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 68: posting lifecycle signals. Every search records what it returned (sightings
// keyed like item 24's search_seen), a complete saved-search check marks what it no
// longer returns, and the search, schedule and job views read the signals back. It is
// all local and deterministic: no model, and no request a search was not making anyway.

// requirementsHash hashes what a posting requires, as the parser reads it: the
// requirement lines and the required and preferred skills. Rewording the intro or the
// benefits does not change it; a new requirement does. It is "" when the text names
// none, so a posting whose description was not fetched never looks changed.
func requirementsHash(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	parsed := parser.Parse(raw)
	parts := make([]string, 0, len(parsed.Requirements)+len(parsed.ReqTechSkills)+len(parsed.PrefTechSkills)+2)
	for _, line := range parsed.Requirements {
		parts = append(parts, strings.Join(strings.Fields(strings.ToLower(line)), " "))
	}
	slices.Sort(parts)
	parts = append(parts, "req:"+strings.Join(parsed.ReqTechSkills, ","), "pref:"+strings.Join(parsed.PrefTechSkills, ","))
	if len(parsed.Requirements)+len(parsed.ReqTechSkills)+len(parsed.PrefTechSkills) == 0 {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

// postingSightings turns returned postings into sightings. Call it before RawText is dropped.
func postingSightings(postings []connectors.Posting) []store.PostingSighting {
	out := make([]store.PostingSighting, 0, len(postings))
	for _, p := range postings {
		key := searchSeenKey(p)
		if key == "" {
			continue
		}
		out = append(out, store.PostingSighting{
			Key:         key,
			RoleKey:     store.RoleKey(p.CompanyName, p.PositionTitle, p.Location),
			ContentHash: requirementsHash(p.RawText),
		})
	}
	return out
}

// recordLifecycle records one search's postings. Best-effort: tracking never fails a search.
func (s *Server) recordLifecycle(ctx context.Context, postings []connectors.Posting, at time.Time) {
	_ = s.store.RecordPostingSightings(ctx, postingSightings(postings), at)
}

// completeCheck reports whether a result is every posting the search matches, so a posting
// missing from it is really gone and not just ranked off the page or skipped by a failure.
func completeCheck(result connectors.SearchResult) bool {
	return !result.Partial && !result.RateLimited && len(result.Errors) == 0 && !result.HasMore
}

// sameSearch reports whether two results came from the same query as far as the result can
// tell, so an edited saved search does not report the old query's postings as vanished.
func sameSearch(a, b connectors.SearchResult) bool {
	return slices.Equal(a.KeywordsUsed, b.KeywordsUsed) && a.WorkModeUsed == b.WorkModeUsed &&
		slices.Equal(a.Companies, b.Companies)
}

// markVanished marks the postings of the previous check that a complete check of the same
// search no longer returns. since is when the check started: a posting any search saw
// after that is still listed. Best-effort, like recordLifecycle.
func (s *Server) markVanished(ctx context.Context, previous, current connectors.SearchResult, since, at time.Time) {
	if len(previous.Postings) == 0 || !completeCheck(previous) || !completeCheck(current) || !sameSearch(previous, current) {
		return
	}
	present := make(map[string]bool, len(current.Postings))
	for _, p := range current.Postings {
		present[searchSeenKey(p)] = true
	}
	var gone []string
	for _, p := range previous.Postings {
		if key := searchSeenKey(p); key != "" && !present[key] {
			gone = append(gone, key)
		}
	}
	_ = s.store.MarkPostingsVanished(ctx, gone, since, at)
}

// enrichLifecycle attaches lifecycle signals to postings that have any.
func (s *Server) enrichLifecycle(ctx context.Context, postings []connectors.Posting) {
	if len(postings) == 0 {
		return
	}
	keys := make([]string, 0, len(postings))
	for i := range postings {
		keys = append(keys, searchSeenKey(postings[i]))
	}
	info, err := s.store.PostingLifecycles(ctx, keys, time.Now())
	if err != nil {
		return
	}
	for i := range postings {
		if life, ok := info[searchSeenKey(postings[i])]; ok {
			postings[i].Lifecycle = &life
		}
	}
}

// enrichLifecycleJobs does the same for saved jobs, keyed from their board identity.
func (s *Server) enrichLifecycleJobs(ctx context.Context, jobs []models.Job) {
	keys := make([]string, 0, len(jobs))
	for i := range jobs {
		if key := jobSeenKey(jobs[i]); key != "" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return
	}
	info, err := s.store.PostingLifecycles(ctx, keys, time.Now())
	if err != nil {
		return
	}
	for i := range jobs {
		if life, ok := info[jobSeenKey(jobs[i])]; ok {
			jobs[i].Lifecycle = &life
		}
	}
}
