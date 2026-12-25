package api

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
	"github.com/tlmcguire/fistbump/backend/internal/vecmath"
)

// The semantic ranking boost is opt-in (search.semantic_boost) and best-effort: every failure
// path leaves the deterministic ranking exactly as it was and says so in SemanticNote.
const (
	// semanticBlendWeight is the published share of the blend score that comes from semantic
	// similarity. The rest is the deterministic score (the connector's relevance score when it
	// has one, the position in the deterministic order otherwise).
	semanticBlendWeight = 0.4
	// ftsRecallCap bounds how many catalog listings one boosted discovery search may add.
	ftsRecallCap = 40
	// listingIndexDays is how long catalog listings stay recallable through the FTS5 index.
	listingIndexDays = 7
	// queryEmbedTimeout bounds the single query embedding of a boosted search.
	queryEmbedTimeout = 20 * time.Second
)

// boostEnabled reports whether the semantic ranking boost setting is on.
func (s *Server) boostEnabled(ctx context.Context) bool {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return false
	}
	return settings["search.semantic_boost"] == "on"
}

// queryText is the text embedded for a search: its keywords and title expression, in order.
// The location and filters are deliberately left out — they gate candidates deterministically
// and would only add noise to the similarity signal.
func queryText(q connectors.Query) string {
	parts := make([]string, 0, len(q.Keywords)+1)
	parts = append(parts, q.Keywords...)
	if t := strings.TrimSpace(q.TitleExpression); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// ensureQueryVector returns the cached embedding of the search query, embedding and caching it
// when missing. The cache makes repeated searches score identically (the acceptance criterion
// for the boost), because the vector is computed once and reused.
func (s *Server) ensureQueryVector(ctx context.Context, q connectors.Query, modelID string) ([]float32, error) {
	text := queryText(q)
	if text == "" {
		return nil, nil // nothing to compare against; the caller skips semantic scoring
	}
	hash := embedHash("query", text)
	if vec, err := s.store.EmbeddingGet(ctx, hash, modelID); err == nil {
		return vec, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, queryEmbedTimeout)
	defer cancel()
	vecs, err := s.engines.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return nil, errors.New("the embedding model returned no vector")
	}
	if err := s.store.EmbeddingPut(ctx, hash, modelID, vecs[0]); err != nil {
		return nil, err
	}
	return vecs[0], nil
}

// semanticBoost applies the opt-in semantic ranking boost to a finished search result: it
// scores the page's postings against the query, shows the query words behind each score, and
// re-orders a relevance-sorted page by the published blend. It never fails the search: with
// the boost off, no model, or a failed embedding, the result is returned untouched (the boost
// off case is byte-identical to the deterministic ranking by construction) or with a note.
func (s *Server) semanticBoost(ctx context.Context, q connectors.Query, result *connectors.SearchResult) {
	if !s.boostEnabled(ctx) || len(result.Postings) == 0 {
		return
	}
	modelID, ok := s.embeddingModelID()
	if !ok {
		result.SemanticNote = "Semantic ranking is off: install an embedding model in Settings to use it."
		return
	}
	if !s.scoreSemanticPage(ctx, q, result, modelID) {
		return
	}
	// The blend re-orders a relevance page only. A sort the user asked for (fit, pay, newest,
	// ratings) stands: the semantic score is shown on those results but does not move them.
	if q.Sort != "" && q.Sort != connectors.SortRelevance {
		return
	}
	n := len(result.Postings)
	blend := make([]float64, n)
	for i := range result.Postings {
		det := result.Postings[i].Score
		if det <= 0 {
			// No connector score (discovery and custom sources): the position in the
			// deterministic order is the score, best position 1, worst 0.
			det = 1
			if n > 1 {
				det = 1 - float64(i)/float64(n-1)
			}
		}
		blend[i] = (1-semanticBlendWeight)*det + semanticBlendWeight*result.Postings[i].SemanticScore
	}
	sort.SliceStable(result.Postings, func(i, j int) bool { return blend[i] > blend[j] })
}

// scoreSemanticPage scores the result page against the query, caches the vectors, and shows the
// query words behind each score. It never re-orders; the caller decides whether the blend
// applies. False means nothing could be scored: no postings, no query text, or a failed
// embedding — the last sets SemanticNote so the search stays honest about the fallback.
func (s *Server) scoreSemanticPage(ctx context.Context, q connectors.Query, result *connectors.SearchResult, modelID string) bool {
	if len(result.Postings) == 0 {
		return false
	}
	queryVec, err := s.ensureQueryVector(ctx, q, modelID)
	if err != nil {
		slog.Warn("semantic boost skipped", "error", err)
		result.SemanticNote = "Semantic ranking could not run, so results are ranked deterministically."
		return false
	}
	if queryVec == nil {
		return false // a search with no keywords and no title expression has nothing to embed
	}
	idxs := make([]int, len(result.Postings))
	for i := range idxs {
		idxs[i] = i
	}
	vecs, err := s.embedPostings(ctx, modelID, idxs, result.Postings)
	if err != nil {
		slog.Warn("semantic boost skipped", "error", err)
		result.SemanticNote = "Semantic ranking could not run, so results are ranked deterministically."
		return false
	}
	for i := range result.Postings {
		vec, has := vecs[i]
		if !has || len(vec) == 0 {
			continue
		}
		sim := vecmath.Cosine(queryVec, vec)
		if sim < 0 {
			sim = 0
		}
		result.Postings[i].SemanticScore = math.Round(sim*1000) / 1000
		if why := semanticWhy(q, result.Postings[i].PositionTitle); len(why) > 0 {
			result.Postings[i].SemanticWhy = why
		}
	}
	return true
}

// semanticWhy names the query words found in the title, in query order, up to five. It is the
// visible evidence behind a semantic score: the words the model saw matched.
func semanticWhy(q connectors.Query, title string) []string {
	titleLower := strings.ToLower(title)
	var why []string
	for _, kw := range q.Keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		if strings.Contains(titleLower, strings.ToLower(kw)) {
			why = append(why, kw)
			if len(why) == 5 {
				break
			}
		}
	}
	return why
}

// semanticRecall widens a discovery search with catalog listings this computer already knows:
// an FTS5 BM25 match over title, company and location, gated by the same hard filters the
// deterministic funnel applies (radius, excluded words, work mode, location) and minus anything
// already in the result set. Returns nothing when the boost is off, there are no keywords, or
// the index cannot be read — recall is additive, never a failure.
func (s *Server) semanticRecall(ctx context.Context, q connectors.Query, rows []connectors.Posting) []connectors.Posting {
	if len(q.Keywords) == 0 {
		return nil
	}
	if _, err := s.store.EnsureListingIndex(ctx, listingIndexDays); err != nil {
		slog.Warn("semantic recall skipped", "error", err)
		return nil
	}
	match := ftsMatch(q.Keywords)
	if match == "" {
		return nil
	}
	hits, err := s.store.ListingIndexSearch(ctx, match, ftsRecallCap)
	if err != nil {
		slog.Warn("semantic recall skipped", "error", err)
		return nil
	}
	have := map[string]bool{}
	for _, p := range rows {
		if p.Identity != "" {
			have[p.Identity] = true
		}
		if key := postingLinkIdentity(p.ListingURL); key != "" {
			have[key] = true
		}
	}
	var out []connectors.Posting
	for _, h := range hits {
		p := connectors.Posting{
			Source:          "catalog",
			DiscoverySource: "catalog",
			CatalogID:       h.ListingID,
			CompanyName:     h.Company,
			PositionTitle:   h.Title,
			Location:        h.Location,
			WorkMode:        h.WorkMode,
			ListingURL:      h.ListingURL,
		}
		p.Identity = postingIdentity(p)
		if have[p.Identity] {
			continue
		}
		if !recallGateOK(q, p) {
			continue
		}
		have[p.Identity] = true
		out = append(out, p)
	}
	return out
}

// recallGateOK applies the deterministic hard gates a recall candidate must pass: the radius,
// the excluded words, the work mode and the location needle. Keyword title matching is the
// part recall exists to widen, so it is not applied here.
func recallGateOK(q connectors.Query, p connectors.Posting) bool {
	if q.WithinRadius != nil && !q.WithinRadius(p.Location) {
		if q.CommuteWithin != nil && !q.CommuteWithin(p.Location) {
			return false
		}
		if q.MaxHybridDays != nil && hybridDaysOver(p, *q.MaxHybridDays) {
			return false
		}
		return false
	}
	titleLower := strings.ToLower(p.PositionTitle)
	for _, ex := range q.Exclude {
		if ex != "" && strings.Contains(titleLower, strings.ToLower(ex)) {
			return false
		}
	}
	if q.WorkMode != "" && q.WorkMode != connectors.WorkModeAny && !strings.EqualFold(p.WorkMode, q.WorkMode) {
		return false
	}
	if needle := strings.ToLower(strings.TrimSpace(q.Location)); needle != "" {
		if !strings.Contains(strings.ToLower(p.Location), needle) && !strings.EqualFold(p.WorkMode, connectors.WorkModeRemote) {
			return false
		}
	}
	return true
}

// ftsMatch builds an FTS5 MATCH expression from validated keyword words: each word quoted, so
// user text can never break the expression syntax, joined with OR so any word can recall a
// listing. Returns "" when no word is left.
func ftsMatch(keywords []string) string {
	var terms []string
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		terms = append(terms, `"`+strings.ReplaceAll(kw, `"`, `""`)+`"`)
	}
	return strings.Join(terms, " OR ")
}
