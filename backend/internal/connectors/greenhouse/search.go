package greenhouse

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

const (
	searchDeadline   = 60 * time.Second // listing the boards; a cold cache at the request pace takes most of a minute
	fillDeadline     = 25 * time.Second // then reading descriptions and rating them, with a clock of its own
	listConcurrency  = 24
	fetchConcurrency = 8
	perCompanyCap    = 3
	payScanCap       = 300 // descriptions read at most when a pay range is set
	payChunk         = 40
	skillScoreTop    = 40 // top title matches re-ranked by skill fit
)

// Search lists the given boards, filters and ranks their postings, and fetches full data for the
// top q.Limit. A board that fails is reported in Errors; Search fails only when every board does.
// The query must already be validated, with Limit and WorkMode set.
func (c *Client) Search(ctx context.Context, q connectors.Query, boards []string) (connectors.SearchResult, error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(parent, searchDeadline)
	defer cancel()

	result := connectors.SearchResult{
		Postings:     []connectors.Posting{},
		Errors:       []connectors.SearchError{},
		Companies:    []string{},
		BoardsTotal:  len(boards),
		KeywordsUsed: q.Keywords,
		WorkModeUsed: q.WorkMode,
	}
	groups := locationGroups(q)
	// A level in the keywords ("junior developer") is a preference: the title match ignores seniority
	// words, so other levels pass, but exact-level postings rank first and the result says which it is.
	implied := map[string]bool{}
	if q.Level == "" || q.Level == connectors.LevelAny {
		for _, k := range q.Keywords {
			if l := Level(k); l != connectors.LevelMid {
				implied[l] = true
				result.LevelWanted = l
			}
		}
	}
	if len(implied) != 1 {
		result.LevelWanted = "" // keywords naming several levels have no single level to report
	}
	oldest := c.cache().now().AddDate(0, 0, -q.PostedWithin)
	progress := connectors.ProgressFrom(ctx) // nil unless the app is watching; counting costs the boards nothing
	progress.SetTotal(len(boards))

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		candidates []connectors.Posting
		failed     = map[string]string{}
		unreached  = map[string]bool{} // boards that could not be reached at all, as opposed to answering badly
		sem        = make(chan struct{}, listConcurrency)
	)
	for _, board := range boards {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				failed[board] = "timed out"
				mu.Unlock()
				return
			}
			var jobs []Listing
			var err error
			saved, stale := false, false
			if q.CachedOnly {
				// Home's matches never list a board: they use what earlier searches left in the cache, at any age.
				entry, ok := c.cache().listing(board)
				if !ok || entry.NotFound {
					return
				}
				jobs = entry.Jobs
			} else {
				// A listing the cache still holds is read from this computer, not from Greenhouse.
				if e, ok := c.cache().listing(board); ok && !e.NotFound && c.cache().fresh(e) {
					saved = true
				}
				jobs, err = c.ListBoard(ctx, board)
				// Unreachable: no connection, no DNS, a timeout. A listing this computer saved earlier is shown
				// at any age instead of nothing, and the board is still reported so the app can say it is offline.
				if err != nil && connectors.IsNetworkError(err) {
					if e, ok := c.cache().listing(board); ok && !e.NotFound {
						jobs, err, saved, stale = e.Jobs, nil, true, true
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			before := len(candidates)
			defer func() { progress.BoardDone(len(candidates) - before) }()
			if stale {
				unreached[board], failed[board] = true, OfflineMessage
			}
			if err != nil {
				failed[board] = errorMessage(ctx, err)
				unreached[board] = connectors.IsNetworkError(err)
				return
			}
			result.BoardsSearched++
			if saved || q.CachedOnly {
				result.BoardsCached++
			}
			result.PostingsScanned += len(jobs)
			for _, l := range jobs {
				p := listingPosting(board, l)
				p.WorkMode = WorkMode(p.Location, p.PositionTitle)
				if q.WithinRadius != nil && !q.WithinRadius(p.Location) {
					if q.CommuteWithin != nil && !q.CommuteWithin(p.Location) {
						continue
					}
					if q.MaxHybridDays != nil && connectors.HybridDaysOver(p, *q.MaxHybridDays) {
						continue
					}
					continue
				}
				if !ModeOK(p.WorkMode, q.WorkMode) || !LocationOK(p.Location, p.WorkMode, groups, q.WorkMode) {
					continue
				}
				if !q.TitleMatches(p.PositionTitle) || !LevelOK(Level(p.PositionTitle), q.Level) || !ExcludeOK(p.PositionTitle, q.Exclude) {
					continue
				}
				if q.PostedWithin > 0 && !p.UpdatedAt.IsZero() && p.UpdatedAt.Before(oldest) {
					continue
				}
				p.TitleScore = 1 // with no keywords, any title fits
				if len(q.Keywords) > 0 {
					p.TitleScore = TitleScore(p.PositionTitle, q.Keywords)
				}
				if p.TitleScore < minTitleScore {
					continue
				}
				p.Exact = len(q.Keywords) > 0 && p.TitleScore == 1 && (len(implied) == 0 || implied[Level(p.PositionTitle)])
				p.Score = Score(p.TitleScore, LocationScore(p.Location, p.WorkMode, groups))
				candidates = append(candidates, p)
			}
		}()
	}
	wg.Wait()

	if err := parent.Err(); err != nil && errors.Is(err, context.Canceled) {
		return result, err // the caller stopped waiting
	}
	// Listing many boards can use up its whole deadline when the cache is cold or the network is busy. Reading the
	// descriptions of the page then gets a deadline of its own, so a slow listing never leaves the results empty.
	cancel()
	ctx, cancelFill := context.WithTimeout(parent, fillDeadline)
	defer cancelFill()
	newest := q.Sort == connectors.SortNewest
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if !newest && a.Exact != b.Exact {
			return a.Exact
		}
		if !newest && a.Score != b.Score {
			return a.Score > b.Score
		}
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return a.UpdatedAt.After(b.UpdatedAt)
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.CompanyName != b.CompanyName {
			return a.CompanyName < b.CompanyName
		}
		if a.PositionTitle != b.PositionTitle {
			return a.PositionTitle < b.PositionTitle
		}
		return a.ExternalID < b.ExternalID
	})

	// Item 82: postings the person asked to hide never reach the count or the page.
	if q.Hide != nil {
		kept := candidates[:0]
		for _, p := range candidates {
			if !q.HidesPosting(p) {
				kept = append(kept, p)
			}
		}
		candidates = kept
	}
	// The same role posted in several places is one result. The best-ranked copy stays and counts the rest.
	candidates = foldDuplicates(candidates)
	if q.SkillScore != nil && !newest {
		c.rankBySkill(ctx, candidates[:min(skillScoreTop, len(candidates))], q.SkillScore, groups)
	}
	result.Matched = len(candidates)
	result.LocationMatched = 0
	if len(groups) > 0 {
		for _, p := range candidates {
			if groupMatches(p.Location, groups) {
				result.LocationMatched++
			}
		}
	}

	for _, p := range candidates {
		if p.Exact {
			result.ExactMatched++
		}
	}

	// Company variety: each company's first perCompanyCap postings come ahead of its later ones, so
	// no company fills a page. Nothing is dropped, so paging reaches every match, and the order is
	// fixed, so no page repeats another.
	var first, later []connectors.Posting
	perCompany := map[string]int{}
	for _, p := range candidates {
		if perCompany[p.Board] < perCompanyCap {
			first = append(first, p)
		} else {
			later = append(later, p)
		}
		perCompany[p.Board]++
	}
	ranked := append(first, later...)

	// Item 45: relevance votes nudge the ranked list before paging, so a voted-up listing can
	// reach page one on the next run of the same search. Everything else keeps its ranked order
	// and nothing is removed, so a vote never hides a listing. Only a relevance search reorders.
	if len(q.Votes) > 0 && (q.Sort == "" || q.Sort == connectors.SortRelevance) {
		ranked = connectors.ApplyVotes(ranked, q.Votes)
	}

	fill := func(posts []connectors.Posting) []*connectors.Posting {
		return c.fill(ctx, posts, &mu, failed)
	}

	var page []connectors.Posting
	sortScores := q.SortsByScore()
	if q.HasPay() || q.HasFit() || q.HasRatingFilter() || q.HasSkills() || q.Clearance != "" || q.EmploymentType != "" || q.HasEligibility() || sortScores {
		// A pay range, a skill fit or a required skill needs the description, so descriptions are read in rank order, a chunk at a
		// time, until the page and one posting more are found or the scan cap is reached.
		var passing []connectors.Posting
		scanned := 0
		for scanned < len(ranked) && scanned < payScanCap && (sortScores || q.UnknownEligibility == "last" || len(passing) < q.Offset+q.Limit+1) && ctx.Err() == nil && !c.limit.active(time.Now()) {
			chunk := ranked[scanned:min(scanned+payChunk, len(ranked), payScanCap)]
			for _, p := range fill(chunk) {
				if p == nil {
					continue
				}
				if q.HasSkills() {
					// The skill filter runs before the fit and rating steps, so those only run on
					// survivors. A posting whose text could not be read cannot show it names the
					// required skills, so it does not pass.
					named := 0
					if p.RawText != "" {
						named = q.SkillsNamed(p.RawText)
					}
					if !q.SkillsOK(named) {
						continue
					}
					p.SkillsNamed = named
				}
				annotateFit(p, q)
				annotateRatings(p, q)
				if !(q.FiltersPay() && p.PayUnknown) && PayOK(p.PayMin, p.PayMax, q.PayMin, q.PayMax, q.RequirePay) && q.FitOK(p.Fit) && q.RatingsOK(p.Ratings) && q.ClearanceOK(p) && q.EmploymentOK(p) && q.EligibilityOK(p) {
					passing = append(passing, *p)
				}
			}
			scanned += len(chunk)
		}
		if sortScores {
			// Best first; a posting with no value for this sort goes last. The sort is stable, so ties keep their relevance order.
			sort.SliceStable(passing, func(i, j int) bool {
				a, aok := q.SortKey(passing[i])
				b, bok := q.SortKey(passing[j])
				if aok != bok {
					return aok
				}
				return a > b
			})
		}
		if q.HasSkills() && !newest && !sortScores {
			// Postings naming more of the requested skills rank higher. The sort is stable, so ties
			// keep their relevance order.
			sort.SliceStable(passing, func(i, j int) bool { return passing[i].SkillsNamed > passing[j].SkillsNamed })
		}
		q.SortUnknownEligibilityLast(passing)
		result.Matched = len(passing)
		result.ExactMatched = 0
		for _, p := range passing {
			if p.Exact {
				result.ExactMatched++
			}
		}
		result.Partial = scanned < len(ranked)
		start := min(q.Offset, len(passing))
		end := min(start+q.Limit, len(passing))
		page = passing[start:end]
		result.HasMore = end < len(passing) || result.Partial
		result.NextOffset = end
		result.LocationMatched = min(result.LocationMatched, len(passing)) // an upper bound, shown only as a count
	} else {
		start := min(q.Offset, len(ranked))
		end := min(start+q.Limit, len(ranked))
		for _, p := range fill(ranked[start:end]) {
			if p != nil {
				annotateFit(p, q)
				annotateRatings(p, q)
				q.ClearanceOK(p)
				q.EmploymentOK(p)
				page = append(page, *p)
			}
		}
		result.HasMore = end < len(ranked)
		result.NextOffset = end
	}
	result.Postings = append(result.Postings, page...)

	for board := range failed {
		result.Errors = append(result.Errors, connectors.SearchError{Board: board, Message: failed[board], Network: unreached[board]})
	}
	sort.Slice(result.Errors, func(i, j int) bool { return result.Errors[i].Board < result.Errors[j].Board })
	for _, e := range result.Errors {
		if e.Message == RateLimitedMessage {
			result.RateLimited = true
		}
	}
	if result.BoardsSearched == 0 && len(boards) > 0 && !q.CachedOnly {
		unreachable := len(result.Errors) > 0
		for _, e := range result.Errors {
			unreachable = unreachable && e.Network
		}
		if unreachable {
			return result, nil // offline with nothing saved: the caller marks it, and shows an honest empty state
		}
		for _, e := range result.Errors {
			if e.Message != RateLimitedMessage {
				return result, fmt.Errorf("%w: every board failed", ErrorUpstream)
			}
		}
		return result, rateLimited() // every board failed because Greenhouse asked for fewer requests
	}
	return result, nil
}

// annotateFit rates a posting whose description is loaded against the resume, when there is one.
func annotateFit(p *connectors.Posting, q connectors.Query) {
	if q.FitOf != nil && p.RawText != "" {
		p.Fit = q.FitOf(p.RawText)
	}
}

// annotateRatings rates a posting whose description is loaded, when the search rates postings.
func annotateRatings(p *connectors.Posting, q connectors.Query) {
	if q.RateOf != nil && q.MatchesRatings() && p.RawText != "" {
		p.Ratings = q.RateOf(*p)
	}
}

// rankBySkill fetches the descriptions of top, scores each against the resume, and re-sorts top in
// place. Exact title matches stay first. A posting whose description fails keeps its score; the
// failure is not reported, because the page fetch will try it again.
func (c *Client) rankBySkill(ctx context.Context, top []connectors.Posting, skillScore func(string) float64, groups []locGroup) {
	var mu sync.Mutex
	full := c.fill(ctx, top, &mu, map[string]string{})
	for i, p := range full {
		if p == nil {
			continue
		}
		p.SkillScore = round2(skillScore(p.RawText))
		p.Score = SkillFitScore(p.TitleScore, p.SkillScore, LocationScore(p.Location, p.WorkMode, groups))
		top[i] = *p
	}
	sort.SliceStable(top, func(i, j int) bool {
		if top[i].Exact != top[j].Exact {
			return top[i].Exact
		}
		return top[i].Score > top[j].Score
	})
}

// foldDuplicates keeps the first posting of each company and title and counts the others in
// Duplicates. The input is ranked, so the kept copy is the best one.
func foldDuplicates(ranked []connectors.Posting) []connectors.Posting {
	index := map[string]int{}
	out := make([]connectors.Posting, 0, len(ranked))
	for _, p := range ranked {
		key := p.Board + "\x00" + strings.Join(titleFields(p.PositionTitle), " ")
		if at, ok := index[key]; ok {
			out[at].Duplicates++
			continue
		}
		index[key] = len(out)
		out = append(out, p)
	}
	return out
}

// fill fetches the description of each posting, at most fetchConcurrency at a time, and returns the
// postings in the same order with nil where a fetch failed. A failure lists the posting's board.
func (c *Client) fill(ctx context.Context, posts []connectors.Posting, mu *sync.Mutex, failed map[string]string) []*connectors.Posting {
	full := make([]*connectors.Posting, len(posts))
	sem := make(chan struct{}, fetchConcurrency)
	var wg sync.WaitGroup
	for i, p := range posts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				failed[p.Board] = "timed out"
				mu.Unlock()
				return
			}
			detail, err := c.fetchCached(ctx, p.Board, p.ExternalID)
			if err != nil {
				mu.Lock()
				failed[p.Board] = errorMessage(ctx, err)
				mu.Unlock()
				return
			}
			// Keep the listing's ranking fields and link rules; take the description from the detail.
			p.RawText = detail.RawText
			p.Dropped = detail.Dropped
			if detail.CompanyName != "" {
				p.CompanyName = detail.CompanyName
			}
			ParsePay(detail.RawText, detail.Location).Apply(&p)
			// A posting whose location says nothing may still say in its text that the role is remote or hybrid.
			if p.WorkMode == connectors.WorkModeOnSite {
				if mode := parser.DescribedMode(detail.RawText); mode != "" {
					p.WorkMode = mode
				}
			}
			full[i] = &p
		}()
	}
	wg.Wait()
	return full
}

// fetchCached is FetchJob through the 24 hour description cache.
func (c *Client) fetchCached(ctx context.Context, board, id string) (connectors.Posting, error) {
	cache := c.cache()
	if p, ok := cache.description(board, id); ok {
		return p, nil
	}
	v, err := c.inflight.do(ctx, "job/"+board+"/"+id, func(ctx context.Context) (any, error) { return c.FetchJob(ctx, board, id) })
	if err != nil {
		return connectors.Posting{}, err
	}
	p := v.(connectors.Posting)
	cache.putDescription(board, id, p)
	return p, nil
}

// RateLimitedMessage is the reason a board or description failed when Greenhouse answered 429. The app looks for it.
const RateLimitedMessage = "Greenhouse is limiting requests"

// OfflineMessage is the reason shown for a board that could not be reached but had a saved listing.
const OfflineMessage = "could not be reached; showing the saved listing"

// errorMessage is the short reason shown for a failed board. It never includes URLs or response text.
func errorMessage(ctx context.Context, err error) string {
	switch {
	case errors.Is(err, ErrorNotFound):
		return "board not found"
	case errors.Is(err, ErrorRateLimited):
		return RateLimitedMessage
	case ctx.Err() != nil:
		return "timed out"
	case errors.Is(err, ErrorUpstream):
		return "Greenhouse did not respond"
	}
	return "request failed"
}
