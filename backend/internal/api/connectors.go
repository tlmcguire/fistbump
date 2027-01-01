package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
	"github.com/tlmcguire/fistbump/backend/internal/cost"
	"github.com/tlmcguire/fistbump/backend/internal/logos"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/places"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Board tokens are lowercase letters, digits, - and _. Job ids are digits. The length caps sit well
// above real values (the longest curated board is 23 characters, ids are about 10 digits) and only
// reject junk before it goes into an outbound URL.
var (
	boardPattern = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	jobIDPattern = regexp.MustCompile(`^[0-9]{1,20}$`)
)

// connectorList is the fixed body of GET /v1/connectors.
var connectorList = []struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}{{"greenhouse", "Greenhouse"}, {"lever", "Lever"}, {"ashby", "Ashby"}}

const (
	// maxLinkLen caps the pasted link before it is parsed.
	maxLinkLen = 2048
	// maxFetchBody caps the search request body (64 KiB) before it is decoded.
	maxFetchBody = 64 << 10
	// The caps below keep one request from fanning out into thousands of outbound requests.
	maxBoards     = 100
	maxKeywords   = 10
	maxKeywordLen = 100
)

// connectorList handles GET /v1/connectors by writing the fixed list.
func (s *Server) connectorList(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, connectorList)
	return nil
}

// validateIDs checks a board and job id. Both routes use it, including for the values ParseLink
// reads from a pasted link, so they accept exactly the same boards and jobs.
func validateIDs(board, jobID string) error {
	if !boardPattern.MatchString(board) {
		return validationFailed("Board token is not valid")
	}
	if !jobIDPattern.MatchString(jobID) {
		return validationFailed("Job id is not valid")
	}
	return nil
}

// chooseBoards returns the de-duplicated board tokens to search: q.Boards if set, else the curated
// boards (limited to q.Categories if given), then narrowed by q.Company. It assumes q is validated.
func chooseBoards(q connectors.Query) []string {
	var tokens []string
	switch {
	case len(q.Boards) > 0:
		tokens = q.Boards
	case len(q.Categories) > 0:
		for _, b := range greenhouse.BoardsFor(q.Categories) {
			tokens = append(tokens, b.Token)
		}
	default:
		tokens = greenhouse.Tokens()
	}

	// An explicit board list is used as given, so the company filter only narrows the curated set.
	want := strings.ToLower(strings.TrimSpace(q.Company))
	filter := want != "" && len(q.Boards) == 0

	seen := make(map[string]bool, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		if seen[token] {
			continue
		}
		if filter && !strings.Contains(strings.ToLower(greenhouse.CompanyFor(token)), want) {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	return out
}

// categoryList handles GET /v1/connectors/greenhouse/categories: the curated industries across Greenhouse, Lever, and Ashby.
func (s *Server) categoryList(w http.ResponseWriter, r *http.Request) error {
	type category struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Parent     *string `json:"parent"`
		BoardCount int     `json:"board_count"`
	}
	out := []category{}
	for _, c := range greenhouse.Categories() {
		count := greenhouse.BoardCount(c.ID) + lever.BoardCount(c.ID) + ashby.BoardCount(c.ID)
		out = append(out, category{c.ID, c.Name, c.Parent, count})
	}
	seenCo := map[string]bool{}
	var companies []string
	for _, list := range [][]string{greenhouse.CompanyNames(), lever.CompanyNames(), ashby.CompanyNames()} {
		for _, name := range list {
			if !seenCo[name] {
				seenCo[name] = true
				companies = append(companies, name)
			}
		}
	}
	for _, src := range []string{"greenhouse", "lever", "ashby"} {
		for _, b := range connectors.PublicBoards(src) {
			if b.Company != "" && !seenCo[b.Company] {
				seenCo[b.Company] = true
				companies = append(companies, b.Company)
			}
		}
	}
	sort.Strings(companies)
	total := len(greenhouse.Tokens()) + len(lever.Tokens()) + len(ashby.Tokens()) +
		len(connectors.PublicBoards("greenhouse")) + len(connectors.PublicBoards("lever")) + len(connectors.PublicBoards("ashby"))
	writeJSON(w, http.StatusOK, struct {
		Categories []category `json:"categories"`
		Companies  []string   `json:"companies"`
		BoardTotal int        `json:"board_total"`
		VerifiedAt string     `json:"verified_at"`
		Notice     string     `json:"notice"`
	}{out, companies, total, greenhouse.VerifiedAt(), "These lists cover Greenhouse, Lever, and Ashby boards. Add any company board in Settings."})
	return nil
}

// categoryUpdate handles PUT /v1/connectors/greenhouse/categories/{category}: marks an industry the
// person is open to. The backend does not apply it to searches; the UI pre-selects these industries
// as the search's categories, which the person can change for one search.
func (s *Server) categoryUpdate(w http.ResponseWriter, r *http.Request) error {
	id := strings.TrimSpace(r.PathValue("category"))
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Enabled == nil {
		return validationError("enabled", "enabled is required")
	}
	name := ""
	known := false
	for _, c := range greenhouse.Categories() {
		if c.ID == id {
			name, known = c.Name, true
			break
		}
	}
	if !known {
		return notFound("Category not found")
	}
	vals, err := s.store.GetSettings(r.Context())
	if err != nil {
		return storeError(err, "Settings")
	}
	list, _ := vals["connectors.greenhouse.categories"].([]string)
	out := list[:0:0]
	found := false
	for _, v := range list {
		if v == id {
			found = true
			continue
		}
		out = append(out, v)
	}
	if *body.Enabled && !found {
		out = append(out, id)
	}
	if err := s.putSetting(r.Context(), "connectors.greenhouse.categories", out); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "name": name, "enabled": *body.Enabled})
	return nil
}

// searchProgress handles GET /v1/connectors/search/progress: how many boards the search the app started has read so far,
// and how many postings fit. It answers from memory and never asks a board for anything.
func (s *Server) searchProgress(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, s.progress.Load().Snapshot())
	return nil
}

// greenhouseFetch searches the curated boards and returns ranked postings with their descriptions.
// It answers 422 for an invalid query and 502 only when every board failed.
func (s *Server) greenhouseFetch(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Query connectors.Query `json:"query"`
		Track bool             `json:"track"` // the app will ask how far this search has got
	}
	if err := decodeJSONLimit(w, r, &body, maxFetchBody); err != nil {
		return err
	}
	if body.Track {
		progress := &connectors.Progress{}
		s.progress.Store(progress)
		defer progress.Finish()
		r = r.WithContext(connectors.WithProgress(r.Context(), progress))
	}

	return s.searchPostings(w, r, body.Query)
}

func (s *Server) searchPostings(w http.ResponseWriter, r *http.Request, q connectors.Query) error {
	result, err := s.runSearch(r.Context(), q)
	if err != nil {
		return err
	}
	// Item 68: a live search's postings are sightings too, recorded before reading
	// the signals back so a change this search found shows at once.
	s.recordLifecycle(r.Context(), result.Postings, time.Now())
	// Item 24: a live search has no search of its own, so every sighting counts.
	s.enrichSeen(r.Context(), result.Postings, 0)
	s.enrichLifecycle(r.Context(), result.Postings)
	flagPostings(result.Postings)
	s.markSaved(r.Context(), result.Postings) // item 82
	writeJSON(w, http.StatusOK, result)
	return nil
}

func (s *Server) runSearch(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	q.Source = strings.ToLower(strings.TrimSpace(q.Source))
	if q.Source != "catalog" && q.Source != "community" && q.Source != "discovery" && s.search == nil {
		return connectors.SearchResult{}, notImplemented()
	}
	keywords := q.Keywords[:0]
	for _, keyword := range q.Keywords {
		if keyword = strings.TrimSpace(keyword); keyword != "" {
			keywords = append(keywords, keyword)
		}
	}
	q.Keywords = keywords
	// With nothing to search by, fall back to the user's target positions, then their latest job title.
	if len(q.Keywords) == 0 && strings.TrimSpace(q.TitleExpression) == "" && q.RadiusMiles == 0 && strings.TrimSpace(q.Location) == "" && len(q.Locations) == 0 && len(q.Skills) == 0 && len(q.Categories) == 0 && len(q.Boards) == 0 && strings.TrimSpace(q.Company) == "" && q.Source == "" {
		q.Keywords = s.defaultKeywords(ctx)
	}
	exclude := make([]string, 0, len(q.Exclude))
	for _, word := range q.Exclude {
		if word = strings.TrimSpace(word); word != "" {
			exclude = append(exclude, word)
		}
	}
	q.Exclude = exclude
	if q.Limit == 0 {
		q.Limit = 20
	}
	if q.WorkMode == "" {
		q.WorkMode = "Any"
	}

	if q.DiscoveryDepth != 0 && q.DiscoveryDepth != 100 && q.DiscoveryDepth != 300 && q.DiscoveryDepth != 600 {
		return connectors.SearchResult{}, validationFailed("Choose a discovery depth of 100, 300, or 600 candidates per source")
	}
	if q.Source != "discovery" && (q.DiscoveryDepth != 0 || q.DiscoveryToken != "") || len(q.DiscoveryToken) > 80 {
		return connectors.SearchResult{}, validationFailed("Discovery depth and session apply to combined searches")
	}
	if len(q.DiscoveryFeeds) > 0 {
		if q.Source != "discovery" {
			return connectors.SearchResult{}, validationFailed("Choose combined discovery to search multiple feeds")
		}
		seen := map[string]bool{}
		for _, source := range q.DiscoveryFeeds {
			if (!feeds.Is(source) && source != webDiscoverySource) || seen[source] {
				return connectors.SearchResult{}, validationFailed("Choose each available job feed at most once")
			}
			seen[source] = true
		}
	}
	if err := q.Validate(); err != nil {
		return connectors.SearchResult{}, validationFailed(err.Error())
	}
	q.PrepareTitleExpression()
	// Keywords are optional when the search is narrowed some other way: a place, an industry, ATS source or boards.
	if len(q.Keywords) == 0 && strings.TrimSpace(q.TitleExpression) == "" && q.RadiusMiles == 0 && strings.TrimSpace(q.Location) == "" && len(q.Locations) == 0 && len(q.Skills) == 0 && len(q.Categories) == 0 && len(q.Boards) == 0 && strings.TrimSpace(q.Company) == "" && q.Source == "" {
		return connectors.SearchResult{}, validationFailed("Enter keywords, a location or an industry to search")
	}
	if len(q.Keywords) > maxKeywords {
		return connectors.SearchResult{}, validationFailed("Too many keywords")
	}
	for _, word := range q.Exclude {
		if len(word) > maxKeywordLen {
			return connectors.SearchResult{}, validationFailed("A word to exclude is too long")
		}
	}
	for _, keyword := range q.Keywords {
		if len(keyword) > maxKeywordLen {
			return connectors.SearchResult{}, validationFailed("A keyword is too long")
		}
	}
	for _, category := range q.Categories {
		if _, ok := greenhouse.FindCategory(category); !ok {
			return connectors.SearchResult{}, validationFailed("Category is not valid")
		}
	}
	// Board tokens are checked here, not in Query.Validate, because boardPattern lives in this package.
	if len(q.Boards) > maxBoards {
		return connectors.SearchResult{}, validationFailed("Too many boards")
	}
	for _, board := range q.Boards {
		if !boardPattern.MatchString(board) {
			return connectors.SearchResult{}, validationFailed("Board token is not valid")
		}
	}

	if q.MaxCommuteMiles != nil {
		origin := q.Location
		if strings.TrimSpace(origin) == "" {
			if profile, err := s.store.GetProfile(ctx); err == nil && profile.HomeLocation != nil {
				origin = *profile.HomeLocation
			}
		}
		if strings.TrimSpace(origin) == "" {
			return connectors.SearchResult{}, validationFailed("Set a search location or a home location on your resume before using a commute limit")
		}
		match, ok := places.Within(origin, *q.MaxCommuteMiles)
		if !ok {
			return connectors.SearchResult{}, validationFailed("The home location is not a recognized place")
		}
		q.CommuteWithin = match
	}

	if q.RadiusMiles != 0 {
		match, err := s.radiusMatcher(ctx, q.Location, q.RadiusMiles)
		if err != nil {
			return connectors.SearchResult{}, err
		}
		q.WithinRadius = match
		q.Location = ""   // the entered location is the radius center in this mode
		q.Locations = nil // so is every listed place; the radius replaces them
	}

	// Required skills are normalized once here, where every search path goes through, and the
	// counting hook they need comes from the parser's skill dictionary.
	prepareSkills(&q)

	// The user can turn the resume off: the postings are then neither rated against it nor
	// ranked by it, and the fit filters do not apply.
	if !q.MatchesResume() {
		q.MinFit = 0
		q.MaxMissing = nil
	} else {
		q.SkillScore = s.skillScorer(ctx)
		q.FitOf = s.fitOf(ctx)
	}
	// A sort by fit or by a rating needs that part switched on.
	switch q.Sort {
	case connectors.SortFit:
		if !q.MatchesResume() {
			return connectors.SearchResult{}, validationFailed("Turn on matching with your resume to sort by fit")
		}
	case connectors.SortPay, connectors.SortBenefits, connectors.SortLiving, connectors.SortOverall:
		if !q.MatchesRatings() {
			return connectors.SearchResult{}, validationFailed("Turn on the pay, benefits and cost of living ratings to sort this way")
		}
	}
	// The ratings can be turned off too; their filters then do not apply.
	if !q.MatchesRatings() {
		q.MinPayRating, q.MinBenefits, q.MinLiving = "", "", ""
	} else {
		q.RateOf = s.rateOf(ctx)
	}
	if q.HasFit() && q.FitOf == nil {
		return connectors.SearchResult{}, conflict("Add your resume first, so jobs can be filtered by how well you fit")
	}
	var expanded []string
	// The user's own keywords, before title expansion adds related ones: item 44's match facts
	// explain the search as it was asked, not the expansion.
	askedKeywords := append([]string(nil), q.Keywords...)
	if q.ExpandTitles {
		expanded = connectors.RelatedTitles(q.Keywords, maxKeywords-len(q.Keywords))
		q.Keywords = append(q.Keywords, expanded...)
	}
	// Item 45: relevance votes nudge the next run of this search. They are read from local
	// storage before the ranking runs; when the store cannot be read the search simply runs
	// without votes, because a missing vote must never fail a search.
	votes, _ := s.store.SearchFeedback(ctx)
	q.Votes = votes
	hider := s.installHider(ctx, &q) // item 82: nil unless hide_saved or hide_seen is on
	result, err := s.findPostings(ctx, q)
	if hider != nil {
		result.HiddenSaved, result.HiddenSeen = len(hider.hiddenSaved), len(hider.hiddenSeen)
	}
	result.ExpandedTitles = expanded
	if err != nil {
		return result, err
	}
	result.MarkOffline()
	for i := range result.Postings {
		p := &result.Postings[i]
		if p.Source == "" {
			p.Source = "greenhouse"
		}
		if p.Identity == "" {
			p.Identity = postingIdentity(*p)
		}
		p.VoteKey = connectors.VoteKey(*p)
		p.Vote = votes[p.VoteKey]
	}
	annotateMatches(result.Postings, q, askedKeywords)
	// The opt-in semantic boost scores and blends the finished page. With the boost off this
	// returns immediately and the result is byte-identical to the deterministic ranking.
	s.semanticBoost(ctx, q, &result)
	// Item 45: the votes have the last word on a relevance search. The ranking paths already
	// bumped before paging; this applies the same stable bump to the finished page, so paths
	// that rank elsewhere (catalog, community, discovery) reorder too, and running it again is
	// a no-op. Nothing is removed by a vote.
	if len(votes) > 0 && (q.Sort == "" || q.Sort == connectors.SortRelevance) {
		result.Postings = connectors.ApplyVotes(result.Postings, votes)
	}
	return result, nil
}

func (s *Server) findPostings(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	switch q.Source {
	case "catalog":
		return s.catalogSearch(ctx, q)
	case "community":
		return s.communitySearch(ctx, q)
	case "discovery":
		return s.discoverySearch(ctx, q)
	case "lever", "ashby":
		return s.searchCustomATS(ctx, q, q.Source), nil
	}
	if ats.Is(q.Source) {
		return s.searchCustomATS(ctx, q, q.Source), nil
	}
	if feeds.Is(q.Source) {
		return s.searchFeed(ctx, q, q.Source)
	}
	if s.search == nil {
		return connectors.SearchResult{}, notImplemented()
	}

	boards := s.chooseBoardsWithCustom(ctx, q)
	named := strings.TrimSpace(q.Company) != "" && len(q.Boards) == 0 // the search is for one company
	guessed := false
	if len(boards) == 0 && named {
		// The curated list has no such company. Greenhouse board tokens are usually the company name,
		// so try that; one listing request tells us whether the board exists.
		boards, guessed = guessBoards(q.Company), true
	}
	if len(boards) == 0 {
		if named {
			return noCompanyResult(q), nil
		}
		return connectors.SearchResult{}, validationFailed("No boards match this search")
	}

	result, err := s.search.Search(ctx, q, boards)
	ghMissed := guessed && (err != nil || result.BoardsSearched == 0)
	if !ghMissed && err != nil {
		return connectors.SearchResult{}, greenhouseError(err)
	}
	if ghMissed {
		// A guessed company board that is simply not there is "no such company". One that could not be reached
		// is a connection problem, and keeps its errors so the search can be marked offline.
		unreached := []connectors.SearchError{}
		for _, e := range result.Errors {
			if e.Network {
				unreached = append(unreached, e)
			}
		}
		if len(unreached) != len(result.Errors) {
			unreached = unreached[:0]
		}
		result = connectors.SearchResult{
			Postings:     []connectors.Posting{},
			Errors:       unreached,
			Companies:    []string{},
			KeywordsUsed: q.Keywords,
			WorkModeUsed: q.WorkMode,
		}
	} else if named {
		result.Companies = companyNames(boards)
	}
	// Nil slices would encode as null; the app expects arrays.
	if result.Postings == nil {
		result.Postings = []connectors.Posting{}
	}
	if result.Errors == nil {
		result.Errors = []connectors.SearchError{}
	}
	// When searching all ATS sources on the first page, also merge matching postings from Lever and Ashby
	// (only when those clients are configured on the server, so offline tests never hit the network).
	if q.Source == "" && q.Offset == 0 && len(q.Boards) == 0 {
		var extras []connectors.Posting
		for _, pair := range []struct {
			src string
			ok  bool
		}{{"ashby", s.ashby != nil}, {"lever", s.lever != nil}} {
			if !pair.ok {
				continue
			}
			extra := s.searchCustomATS(ctx, q, pair.src)
			if extra.BoardsTotal > 0 {
				result.BoardsTotal += extra.BoardsTotal
				result.BoardsSearched += extra.BoardsSearched
				result.BoardsCached += extra.BoardsCached
				result.PostingsScanned += extra.PostingsScanned
				result.Matched += extra.Matched
				result.Errors = append(result.Errors, extra.Errors...)
				if named && len(extra.Companies) > 0 {
					result.Companies = append(result.Companies, extra.Companies...)
				}
				extras = append(extras, extra.Postings...)
			}
		}
		// The other ATSs are read for the boards the person watches only, so an "all sources" search asks them for nothing
		// unless they were asked to look at one.
		for _, src := range ats.Sources {
			extra := s.searchCustomATS(ctx, q, src)
			if extra.BoardsTotal == 0 {
				continue
			}
			result.BoardsTotal += extra.BoardsTotal
			result.BoardsSearched += extra.BoardsSearched
			result.BoardsCached += extra.BoardsCached
			result.PostingsScanned += extra.PostingsScanned
			result.Matched += extra.Matched
			result.Errors = append(result.Errors, extra.Errors...)
			extras = append(extras, extra.Postings...)
		}
		if len(extras) > 0 {
			result.Postings = interleavePostings(result.Postings, extras, q.Limit)
		}
	}
	if ghMissed && result.BoardsSearched == 0 && len(result.Errors) == 0 {
		return noCompanyResult(q), nil
	}
	return result, nil
}

// interleavePostings blends Greenhouse and Lever/Ashby postings so non-Greenhouse ATS matches
// appear visibly on page 1 instead of being hidden whenever Greenhouse fills the page.
func interleavePostings(primary, extra []connectors.Posting, limit int) []connectors.Posting {
	if len(extra) == 0 {
		return primary
	}
	if len(primary) == 0 {
		if len(extra) > limit {
			return extra[:limit]
		}
		return extra
	}
	out := make([]connectors.Posting, 0, min(limit, len(primary)+len(extra)))
	pi, ei := 0, 0
	for len(out) < limit && (pi < len(primary) || ei < len(extra)) {
		for k := 0; k < 2 && pi < len(primary) && len(out) < limit; k++ {
			out = append(out, primary[pi])
			pi++
		}
		if ei < len(extra) && len(out) < limit {
			out = append(out, extra[ei])
			ei++
		}
	}
	return out
}

// searchCustomATS searches curated + watchlisted (or company-named) Lever or Ashby boards concurrently.
func (s *Server) searchCustomATS(ctx context.Context, q connectors.Query, source string) connectors.SearchResult {
	result := connectors.SearchResult{
		Postings:     []connectors.Posting{},
		Errors:       []connectors.SearchError{},
		Companies:    []string{},
		KeywordsUsed: q.Keywords,
		WorkModeUsed: q.WorkMode,
	}
	type boardTarget struct {
		token       string
		watchlisted bool
	}
	var targets []boardTarget
	seen := map[string]bool{}
	wantCompany := strings.ToLower(strings.TrimSpace(q.Company))
	addTarget := func(token string, watchlisted bool) {
		token = strings.TrimSpace(token)
		key := strings.ToLower(token)
		if !validBoard(source, token) || seen[key] {
			return
		}
		seen[key] = true
		targets = append(targets, boardTarget{token: token, watchlisted: watchlisted})
	}

	if len(q.Boards) > 0 {
		for _, token := range q.Boards {
			addTarget(token, true)
		}
	} else {
		// 1. User-watchlisted boards for this ATS.
		if vals, err := s.store.GetSettings(ctx); err == nil {
			if custom, ok := vals["connectors.custom_boards"].([]string); ok {
				for _, entry := range custom {
					src, token, ok := strings.Cut(strings.ToLower(strings.TrimSpace(entry)), ":")
					if !ok || strings.TrimSpace(src) != source {
						continue
					}
					if wantCompany != "" && !strings.Contains(token, wantCompany) {
						continue
					}
					addTarget(token, true)
				}
			}
			// 1b. Boards other Fistbump users shared (connectors.community_boards), searched like the built-in list.
			if shared, ok := vals["connectors.community_boards"].([]string); ok {
				for _, entry := range shared {
					src, token, ok := strings.Cut(strings.ToLower(strings.TrimSpace(entry)), ":")
					if !ok || strings.TrimSpace(src) != source {
						continue
					}
					if wantCompany != "" && !strings.Contains(token, wantCompany) {
						continue
					}
					addTarget(token, false)
				}
			}
		}

		// 2. Curated boards for this ATS (narrowed by q.Categories and/or q.Company).
		if source == "lever" {
			var curated []lever.Board
			if len(q.Categories) > 0 {
				curated = lever.BoardsFor(q.Categories)
			} else {
				for _, tok := range lever.Tokens() {
					curated = append(curated, lever.Board{Token: tok, Company: lever.CompanyFor(tok)})
				}
			}
			for _, b := range curated {
				if wantCompany != "" && !strings.Contains(strings.ToLower(b.Company), wantCompany) && !strings.Contains(strings.ToLower(b.Token), wantCompany) {
					continue
				}
				addTarget(b.Token, false)
			}
		} else if source == "ashby" {
			var curated []ashby.Board
			if len(q.Categories) > 0 {
				curated = ashby.BoardsFor(q.Categories)
			} else {
				for _, tok := range ashby.Tokens() {
					curated = append(curated, ashby.Board{Token: tok, Company: ashby.CompanyFor(tok)})
				}
			}
			for _, b := range curated {
				if wantCompany != "" && !strings.Contains(strings.ToLower(b.Company), wantCompany) && !strings.Contains(strings.ToLower(b.Token), wantCompany) {
					continue
				}
				addTarget(b.Token, false)
			}
		}

		// 2a. The seed boards of the other ATSs, only when that source was picked by name.
		if ats.Is(source) && q.Source == source {
			for _, b := range ats.Seeds(source) {
				if wantCompany != "" && !strings.Contains(strings.ToLower(b.Company), wantCompany) && !strings.Contains(strings.ToLower(b.Token), wantCompany) {
					continue
				}
				addTarget(b.Token, false)
			}
		}

		// 2b. Public-dataset boards for this ATS (when not narrowed to a specific curated category).
		if len(q.Categories) == 0 {
			for _, b := range connectors.PublicBoards(source) {
				if wantCompany != "" && !strings.Contains(strings.ToLower(b.Company), wantCompany) && !strings.Contains(strings.ToLower(b.Token), wantCompany) {
					continue
				}
				addTarget(b.Token, false)
			}
		}

		// 3. If searching a specific company not in our curated list, try guessing the slug.
		if len(targets) == 0 && wantCompany != "" && (!ats.Is(source) || q.Source == source) {
			for _, g := range guessBoards(q.Company) {
				addTarget(g, false)
			}
		}
	}

	result.BoardsTotal = len(targets)
	if len(targets) == 0 {
		return result
	}

	type boardLister interface {
		ListBoard(ctx context.Context, board string) ([]connectors.Posting, error)
	}
	type cachedBoardLister interface {
		CachedBoard(board string) ([]connectors.Posting, error, bool)
	}
	var lister boardLister
	if ats.Is(source) {
		lister = s.atsClient(source)
	} else if source == "lever" {
		if l, ok := s.lever.(boardLister); ok && l != nil {
			lister = l
		} else {
			lister = lever.NewClient()
		}
	} else {
		if l, ok := s.ashby.(boardLister); ok && l != nil {
			lister = l
		} else {
			lister = ashby.NewClient()
		}
	}

	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	cache, _ := lister.(cachedBoardLister)
	oldest := time.Now().UTC().AddDate(0, 0, -q.PostedWithin)

	var (
		mu      sync.Mutex
		matched []connectors.Posting
		wg      sync.WaitGroup
		sem     = make(chan struct{}, 16)
	)
	for _, tgt := range targets {
		wg.Add(1)
		go func(tgt boardTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			var list []connectors.Posting
			var err error
			if q.CachedOnly {
				if cache == nil {
					return
				}
				var found bool
				list, err, found = cache.CachedBoard(tgt.token)
				if !found {
					return
				}
			} else {
				bctx, cancel := context.WithTimeout(ctx, 6*time.Second)
				list, err = lister.ListBoard(bctx, tgt.token)
				cancel()
			}
			if err != nil {
				// Silently skip 404s on curated/guessed boards so stale slugs do not clutter search errors.
				if !tgt.watchlisted && isNotFound(err) {
					return
				}
				unreached := connectors.IsNetworkError(err)
				if tgt.watchlisted || isRateLimited(err) || unreached {
					mu.Lock()
					if isRateLimited(err) {
						result.RateLimited = true
					}
					result.Errors = append(result.Errors, connectors.SearchError{Board: source + ":" + tgt.token, Message: err.Error(), Network: unreached})
					mu.Unlock()
				}
				return
			}
			var localMatched []connectors.Posting
			for _, p := range list {
				if !customPostingMatches(p, q, oldest) {
					continue
				}
				if q.HasSkills() && p.RawText != "" {
					// A listing that already carries its text is filtered here, before the fit
					// step; one without text waits for finishCustom, which can read it.
					named := q.SkillsNamed(p.RawText)
					if !q.SkillsOK(named) {
						continue
					}
					p.SkillsNamed = named
				}
				if q.FitOf != nil && p.RawText != "" {
					p.Fit = q.FitOf(p.RawText)
				}
				if !q.FitOK(p.Fit) {
					continue
				}
				if q.RateOf != nil && q.MatchesRatings() && p.RawText != "" {
					p.Ratings = q.RateOf(p)
				}
				if !q.RatingsOK(p.Ratings) {
					continue
				}
				localMatched = append(localMatched, p)
			}
			mu.Lock()
			result.BoardsSearched++
			if q.CachedOnly {
				result.BoardsCached++
			}
			result.PostingsScanned += len(list)
			if wantCompany != "" && len(result.Companies) < 10 {
				name := tgt.token
				if ats.Is(source) {
					if n := ats.CompanyFor(source, tgt.token); n != "" {
						name = n
					}
				} else if source == "lever" {
					if n := lever.CompanyFor(tgt.token); n != "" {
						name = n
					}
				} else if n := ashby.CompanyFor(tgt.token); n != "" {
					name = n
				}
				if n := connectors.PublicCompanyFor(source, tgt.token); name == tgt.token && n != "" {
					name = n
				}
				result.Companies = append(result.Companies, name)
			}
			matched = append(matched, localMatched...)
			mu.Unlock()
		}(tgt)
	}
	wg.Wait()

	finishCustom(ctx, &result, matched, q, s.enricher(source))
	return result
}

// finishCustom sorts the matches, takes the page asked for and, for a source whose list carries no description,
// reads the descriptions of that page only and scores them.
func finishCustom(ctx context.Context, result *connectors.SearchResult, matched []connectors.Posting, q connectors.Query, enrich func(context.Context, []connectors.Posting) []connectors.Posting) {
	if q.Hide != nil {
		// Item 82: hidden postings leave before anything is counted, capped or paged.
		kept := make([]connectors.Posting, 0, len(matched))
		for _, posting := range matched {
			if !q.HidesPosting(posting) {
				kept = append(kept, posting)
			}
		}
		matched = kept
	}
	if (q.Clearance != "" || q.EmploymentType != "" || q.HasEligibility() || q.HasSkills()) && enrich != nil {
		// A short-listing connector, a required-skill filter or a clearance filter needs posting
		// bodies first. Bound the extra lookups and report when not every candidate could be examined.
		const clearanceScanCap = 100
		if len(matched) > clearanceScanCap {
			matched = matched[:clearanceScanCap]
			result.Partial = true
		}
		matched = enrich(ctx, matched)
		enrich = nil
	}
	filtered := matched[:0]
	for _, posting := range matched {
		if q.ClearanceOK(&posting) && q.EmploymentOK(&posting) && q.EligibilityOK(&posting) {
			filtered = append(filtered, posting)
		}
	}
	matched = filtered
	if q.HasSkills() {
		// The requirement is checked against each posting's text, now that descriptions are read.
		// A posting whose text could not be read cannot show it names the required skills.
		skills := matched[:0]
		for _, posting := range matched {
			if posting.RawText == "" {
				continue
			}
			named := q.SkillsNamed(posting.RawText)
			if !q.SkillsOK(named) {
				continue
			}
			posting.SkillsNamed = named
			skills = append(skills, posting)
		}
		matched = skills
	}
	sort.SliceStable(matched, func(i, j int) bool {
		switch q.Sort {
		case connectors.SortFit:
			fi, fj := 0, 0
			if matched[i].Fit != nil {
				fi = matched[i].Fit.Percent
			}
			if matched[j].Fit != nil {
				fj = matched[j].Fit.Percent
			}
			if fi != fj {
				return fi > fj
			}
		case connectors.SortPay:
			if matched[i].PayMax != matched[j].PayMax {
				return matched[i].PayMax > matched[j].PayMax
			}
		default:
			// On a relevance search, postings naming more of the requested skills rank higher.
			if q.HasSkills() && (q.Sort == "" || q.Sort == connectors.SortRelevance) && matched[i].SkillsNamed != matched[j].SkillsNamed {
				return matched[i].SkillsNamed > matched[j].SkillsNamed
			}
		}
		return matched[i].UpdatedAt.After(matched[j].UpdatedAt)
	})
	q.SortUnknownEligibilityLast(matched)
	// Item 45: relevance votes nudge the ranked list before paging, so a voted-up listing can
	// reach page one on the next run of the same search. Everything else keeps its ranked order
	// and nothing is removed, so a vote never hides a listing. Only a relevance search reorders.
	if len(q.Votes) > 0 && (q.Sort == "" || q.Sort == connectors.SortRelevance) {
		matched = connectors.ApplyVotes(matched, q.Votes)
	}
	result.Matched = len(matched)
	start := min(q.Offset, len(matched))
	end := min(start+q.Limit, len(matched))
	result.Postings = append(result.Postings, matched[start:end]...)
	if enrich != nil && len(result.Postings) > 0 {
		page := enrich(ctx, result.Postings)
		for i := range page {
			if q.FitOf != nil && page[i].RawText != "" {
				page[i].Fit = q.FitOf(page[i].RawText)
			}
			if q.RateOf != nil && q.MatchesRatings() && page[i].RawText != "" {
				page[i].Ratings = q.RateOf(page[i])
			}
			q.ClearanceOK(&page[i])
			q.EmploymentOK(&page[i])
		}
		result.Postings = page
	}
	result.HasMore = end < len(matched)
	result.NextOffset = end
}

func customPostingMatches(p connectors.Posting, q connectors.Query, oldest time.Time) bool {
	if q.WithinRadius != nil && !q.WithinRadius(p.Location) {
		if q.CommuteWithin != nil && !q.CommuteWithin(p.Location) {
			return false
		}
		if q.MaxHybridDays != nil && hybridDaysOver(p, *q.MaxHybridDays) {
			return false
		}
		return false
	}
	if !q.TitleMatches(p.PositionTitle) {
		return false
	}
	titleLower := strings.ToLower(p.PositionTitle)
	if q.WorkMode != "" && q.WorkMode != connectors.WorkModeAny && !strings.EqualFold(p.WorkMode, q.WorkMode) {
		return false
	}
	// Any one of the requested places lets the posting through; a remote posting
	// passes regardless, since it has no city of its own to match.
	if locs := q.SearchLocations(); len(locs) > 0 {
		place := strings.ToLower(p.Location)
		matched := false
		for _, loc := range locs {
			if strings.Contains(place, strings.ToLower(loc)) {
				matched = true
				break
			}
		}
		if !matched && !strings.EqualFold(p.WorkMode, connectors.WorkModeRemote) {
			return false
		}
	}
	if q.PostedWithin > 0 && !p.UpdatedAt.IsZero() && p.UpdatedAt.Before(oldest) {
		return false
	}
	for _, ex := range q.Exclude {
		if ex != "" && strings.Contains(titleLower, strings.ToLower(ex)) {
			return false
		}
	}
	if len(q.Keywords) > 0 {
		matchedKW := false
		for _, kw := range q.Keywords {
			if strings.Contains(titleLower, strings.ToLower(kw)) || strings.Contains(strings.ToLower(p.RawText), strings.ToLower(kw)) {
				matchedKW = true
				break
			}
		}
		if !matchedKW {
			return false
		}
	}
	if q.FiltersPay() && p.PayUnknown {
		// A salary in a currency that could not be placed is not compared against the range.
		return false
	}
	if q.RequirePay && p.PayMax == 0 {
		return false
	}
	if q.PayMin > 0 && p.PayMax > 0 && p.PayMax < q.PayMin {
		return false
	}
	if q.PayMax > 0 && p.PayMin > 0 && p.PayMin > q.PayMax {
		return false
	}
	return true
}

// companyLogo handles GET /v1/connectors/greenhouse/logo?url=&board=: the company's logo as a data URL,
// from its own site and, failing that, its Greenhouse board page. A company with no usable logo answers 404, which the app shows as a letter instead.
func (s *Server) companyLogo(w http.ResponseWriter, r *http.Request) error {
	if s.logos == nil {
		return notImplemented()
	}
	site, board := r.URL.Query().Get("url"), r.URL.Query().Get("board")
	if (site == "" && board == "") || len(site) > maxLinkLen {
		return validationFailed("Enter a company website link or a board")
	}
	if site != "" {
		if _, err := logos.Host(site); err != nil {
			return validationFailed("The company link must be an https link")
		}
	}
	if board != "" && !boardPattern.MatchString(board) {
		return validationFailed("Board token is not valid")
	}
	logo, err := s.logos.Logo(r.Context(), site, board)
	if err != nil {
		if r.Context().Err() != nil {
			return err
		}
		return notFound("No logo found for this company.")
	}
	writeJSON(w, http.StatusOK, struct {
		ContentType string `json:"content_type"`
		DataURL     string `json:"data_url"`
	}{logo.ContentType, logo.DataURL()})
	return nil
}

// guessBoards turns a company name into likely Greenhouse board tokens: "Acme Corp" gives
// "acmecorp" and "acme-corp".
func guessBoards(company string) []string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(company), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		words = append(words, w)
	}
	var out []string
	for _, token := range []string{strings.Join(words, ""), strings.Join(words, "-")} {
		if boardPattern.MatchString(token) && (len(out) == 0 || out[0] != token) {
			out = append(out, token)
		}
	}
	return out
}

// skillScorer rates posting text against the master resume, for ranking search results by skill
// fit. It returns nil without a profile, so the search keeps its title and location ranking.
func (s *Server) skillScorer(ctx context.Context) func(text string) float64 {
	m, err := s.store.GetMaster(ctx)
	if err != nil || m.Profile == nil {
		return nil
	}
	return func(text string) float64 {
		var j models.Job
		applyParse(&j, s.parse(text))
		return s.analyze(j, m).Score
	}
}

// rateOf rates a posting's pay, benefits and cost of living, using the user's home location and minimum pay.
func (s *Server) rateOf(ctx context.Context) func(p connectors.Posting) *connectors.Ratings {
	home, desired := "", int64(0)
	if m, err := s.store.GetMaster(ctx); err == nil && m.Profile != nil {
		if m.Profile.HomeLocation != nil {
			home = *m.Profile.HomeLocation
		}
		if m.Profile.MinDesiredPay != nil {
			desired = *m.Profile.MinDesiredPay
		}
	}
	return func(p connectors.Posting) *connectors.Ratings {
		r := cost.Rate(cost.Analyze(cost.Input{Title: p.PositionTitle, Location: p.Location, WorkMode: p.WorkMode,
			PayMin: int64(p.PayMin), PayMax: int64(p.PayMax), Text: p.RawText, HomeLocation: home, MinDesiredPay: desired}))
		return &connectors.Ratings{Pay: r.Pay, Benefits: r.Benefits, Living: r.Living,
			PayAmount: int(r.PayAmount), BenefitsScore: r.BenefitsScore, LivingLeft: r.LivingLeft, BenefitsFound: r.Found, LeftMonthly: r.LeftMonthly}
	}
}

// fitOf compares posting text with the master resume's skills: the share of required skills shown, and
// the ones missing. It returns nil without a profile, and a nil result for a posting that lists no required skills.
func (s *Server) fitOf(ctx context.Context) func(text string) *connectors.Fit {
	m, err := s.store.GetMaster(ctx)
	if err != nil || m.Profile == nil {
		return nil
	}
	return func(text string) *connectors.Fit {
		var j models.Job
		applyParse(&j, s.parse(text))
		res := s.analyze(j, m)
		// The technical skills count. A soft skill nobody writes on a resume is not evidence
		// against the person, so a posting that lists only soft skills is not rated at all.
		missing := append([]string{}, res.Required.Tech.Missing...)
		matched := len(res.Required.Tech.Matched)
		likely, because := []string{}, []string{}
		for _, l := range res.Required.Tech.Likely {
			likely, because = append(likely, l.Skill), append(because, l.Because)
		}
		required := matched + len(likely) + len(missing)
		if required == 0 {
			return nil
		}
		return &connectors.Fit{Percent: int(res.Score*100 + 0.5), Matched: matched, Required: required, Missing: missing, Likely: likely, Because: because}
	}
}

// companyNames is the display name of each board, at most ten.
func companyNames(boards []string) []string {
	names := []string{}
	for _, token := range boards {
		if len(names) == 10 {
			break
		}
		if name := greenhouse.CompanyFor(token); name != "" {
			names = append(names, name)
		} else if name := connectors.PublicCompanyFor("greenhouse", token); name != "" {
			names = append(names, name)
		} else {
			names = append(names, token)
		}
	}
	return names
}

// noCompanyResult answers a search for a company whose listings cannot be found: a normal empty
// result with no companies, which the app explains, instead of an error.
func noCompanyResult(q connectors.Query) connectors.SearchResult {
	return connectors.SearchResult{
		Postings:     []connectors.Posting{},
		Errors:       []connectors.SearchError{},
		Companies:    []string{},
		KeywordsUsed: q.Keywords,
		WorkModeUsed: q.WorkMode,
	}
}

// bodyError maps a request-body decode failure to an API error. The messages are fixed because
// the decoder's own text can name Go types.
func bodyError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		e := validationFailed("Request is too large")
		e.cause = err
		return e
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		return badRequest("Request contains invalid JSON")
	}
	return validationFailed("Request has an invalid field")
}

// greenhouseJob returns a listing the app already knows, by board and job id. It serves reloads
// and, later, re-pulling a saved job; a 404 means the posting has closed.
func (s *Server) greenhouseJob(w http.ResponseWriter, r *http.Request) error {
	board, jobID := r.PathValue("board"), r.PathValue("job_id")
	if err := validateIDs(board, jobID); err != nil {
		return err
	}
	return s.writePosting(w, r, board, jobID)
}

// chooseBoardsWithCustom merges user-watchlisted Greenhouse boards from connectors.custom_boards, then the boards
// other users shared (connectors.community_boards).
func (s *Server) chooseBoardsWithCustom(ctx context.Context, q connectors.Query) []string {
	boards := chooseBoards(q)
	if len(q.Boards) > 0 || len(q.Categories) > 0 {
		return boards
	}
	vals, _ := s.store.GetSettings(ctx)
	custom, _ := vals["connectors.custom_boards"].([]string)
	shared, _ := vals["connectors.community_boards"].([]string)
	custom = append(append([]string{}, custom...), shared...)
	want := strings.ToLower(strings.TrimSpace(q.Company))
	seen := make(map[string]bool, len(boards)+len(custom))
	for _, b := range boards {
		seen[b] = true
	}
	for _, entry := range custom {
		src, token := "greenhouse", strings.TrimSpace(strings.ToLower(entry))
		if p, t, ok := strings.Cut(token, ":"); ok {
			src, token = strings.TrimSpace(p), strings.TrimSpace(t)
		}
		if src != "greenhouse" || !boardPattern.MatchString(token) || seen[token] {
			continue
		}
		if want != "" && !strings.Contains(token, want) {
			continue
		}
		seen[token] = true
		boards = append(boards, token)
	}
	if want == "" {
		return boards
	}
	for _, b := range connectors.PublicBoards("greenhouse") {
		if seen[b.Token] {
			continue
		}
		if !strings.Contains(strings.ToLower(b.Company), want) && !strings.Contains(b.Token, want) {
			continue
		}
		seen[b.Token] = true
		boards = append(boards, b.Token)
	}
	return boards
}

// greenhouseLink opens a pasted job link from Greenhouse, Lever, or Ashby.
func (s *Server) greenhouseLink(w http.ResponseWriter, r *http.Request) error {
	raw := r.URL.Query().Get("url")
	if raw == "" {
		return validationFailed("Enter a Greenhouse, Lever, or Ashby job link")
	}
	if len(raw) > maxLinkLen {
		return validationFailed("The job link is too long")
	}
	// A LinkedIn "Apply" redirect is looked through to the employer's page; other LinkedIn, Indeed, Handshake and similar
	// pages are not read, and the message says how to get the employer's own link.
	raw, blocked := unwrapJobLink(raw)
	if blocked != "" {
		return validationFailed(blocked)
	}
	if src, board, id, ok := ats.ParseLink(raw); ok {
		p, err := s.atsClient(src).FetchJob(r.Context(), board, id)
		if err != nil {
			return atsError(src, err)
		}
		writeJSON(w, http.StatusOK, p)
		return nil
	}

	if board, jobID, err := lever.ParseLink(raw); err == nil {
		client := s.lever
		if client == nil {
			client = lever.NewClient()
		}
		p, err := client.FetchJob(r.Context(), board, jobID)
		if err != nil {
			return leverError(err)
		}
		writeJSON(w, http.StatusOK, p)
		return nil
	}
	if board, jobID, err := ashby.ParseLink(raw); err == nil {
		client := s.ashby
		if client == nil {
			client = ashby.NewClient()
		}
		p, err := client.FetchJob(r.Context(), board, jobID)
		if err != nil {
			return ashbyError(err)
		}
		writeJSON(w, http.StatusOK, p)
		return nil
	}

	// ParseLink's error text is written for the user (for example, the explanation for links
	// that carry only gh_jid), so it is passed through as the 422 message.
	board, jobID, err := greenhouse.ParseLink(raw)
	if err != nil {
		return validationFailed(err.Error())
	}
	if err := validateIDs(board, jobID); err != nil {
		return err
	}
	return s.writePosting(w, r, board, jobID)
}

func atsError(source string, err error) error {
	name := ats.Label(source)
	switch {
	case errors.Is(err, ats.ErrNotFound):
		return notFound("This " + name + " job is closed or does not exist.")
	case errors.Is(err, ats.ErrRateLimited):
		return upstreamError(name + " is limiting requests right now. Wait a minute, then try again.")
	case errors.Is(err, ats.ErrUpstream):
		return upstreamError(name + " did not respond. Try again.")
	default:
		return err
	}
}

func leverError(err error) error {
	switch {
	case errors.Is(err, lever.ErrorNotFound):
		return notFound("This Lever job is closed or does not exist.")
	case errors.Is(err, lever.ErrorRateLimited):
		return upstreamError("Lever is limiting requests right now. Wait a minute, then try again.")
	case errors.Is(err, lever.ErrorUpstream):
		return upstreamError("Lever did not respond. Try again.")
	default:
		return err
	}
}

func ashbyError(err error) error {
	switch {
	case errors.Is(err, ashby.ErrorNotFound):
		return notFound("This Ashby job is closed or does not exist.")
	case errors.Is(err, ashby.ErrorRateLimited):
		return upstreamError("Ashby is limiting requests right now. Wait a minute, then try again.")
	case errors.Is(err, ashby.ErrorUpstream):
		return upstreamError("Ashby did not respond. Try again.")
	default:
		return err
	}
}

// writePosting fetches one posting and writes it as JSON. Both routes share it so they cannot
// drift apart. The request's context cancels the Greenhouse call if the app stops waiting.
func (s *Server) writePosting(w http.ResponseWriter, r *http.Request, board, jobID string) error {
	p, err := s.gh.FetchJob(r.Context(), board, jobID)
	if err != nil {
		return greenhouseError(err)
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

// greenhouseError maps the Greenhouse client's errors to API errors. The messages are shown to
// the user. Any other error is returned unchanged and becomes a 500.
func greenhouseError(err error) error {
	switch {
	case errors.Is(err, greenhouse.ErrorNotFound):
		return notFound("This job is closed or does not exist.")
	case errors.Is(err, greenhouse.ErrorRateLimited):
		return upstreamError("Greenhouse is limiting how many requests it answers right now. Wait a minute, then try again.")
	case errors.Is(err, greenhouse.ErrorUpstream):
		return upstreamError("Greenhouse did not respond. Try again.")
	default:
		return err
	}
}

// maxImport caps the postings one import saves.
const maxImport = 50

// greenhouseImport handles POST /v1/connectors/greenhouse/import: it saves postings as jobs, or
// refreshes the ones already saved. Every posting is fetched before anything is written, so a closed
// posting or a Greenhouse failure saves nothing.
func (s *Server) greenhouseImport(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Postings []struct {
			Source     string `json:"source"`
			Board      string `json:"board"`
			ExternalID string `json:"external_id"`
		} `json:"postings"`
	}
	if err := decodeJSONLimit(w, r, &body, maxFetchBody); err != nil {
		return err
	}
	if len(body.Postings) == 0 || len(body.Postings) > maxImport {
		return validationError("postings", "postings must have 1 to 50 entries")
	}
	type key struct{ source, board, id string }
	var keys []key
	seen := map[key]bool{}
	for _, p := range body.Postings {
		src := strings.ToLower(strings.TrimSpace(p.Source))
		if src == "" {
			src = "greenhouse"
		}
		if src == "greenhouse" {
			if err := validateIDs(p.Board, p.ExternalID); err != nil {
				return err
			}
		} else if src != "lever" && src != "ashby" && !ats.Is(src) && !feeds.Is(src) {
			return validationFailed("Unsupported connector source")
		} else if strings.TrimSpace(p.Board) == "" || strings.TrimSpace(p.ExternalID) == "" {
			return validationFailed("Board and job id are required")
		}
		k := key{src, p.Board, p.ExternalID}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}

	// The first failure cancels the other fetches. Greenhouse reports a cancelled fetch as an upstream
	// error, so the failure kept is the first one seen, not the first in request order.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	postings := make([]connectors.Posting, len(keys))
	var (
		mu       sync.Mutex
		failed   error
		failedID string
		wg       sync.WaitGroup
		sem      = make(chan struct{}, 8)
	)
	for i, k := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			p, err := s.fetchConnectorPosting(ctx, k.source, k.board, k.id)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && failed == nil {
				failed, failedID = err, k.id
				cancel()
			}
			postings[i] = p
		}()
	}
	wg.Wait()
	if err := r.Context().Err(); err != nil {
		return err // the app stopped waiting
	}
	if failed != nil {
		apiErr := greenhouseError(failed)
		var e *apiError
		if errors.As(apiErr, &e) && e.Status == http.StatusNotFound {
			e.Details = map[string]any{"external_id": failedID}
		}
		return apiErr
	}

	out := struct {
		Imported  []models.Job `json:"imported"`
		Refreshed []models.Job `json:"refreshed"`
	}{[]models.Job{}, []models.Job{}}
	err := s.store.WithTx(r.Context(), func(tx *store.Store) error {
		for _, p := range postings {
			j, created, err := tx.SaveConnectorJob(r.Context(), s.jobFromPosting(p), true)
			if err != nil {
				return err
			}
			if created {
				out.Imported = append(out.Imported, j)
			} else {
				out.Refreshed = append(out.Refreshed, j)
			}
		}
		return nil
	})
	if err != nil {
		return storeError(err, "Job")
	}
	for _, j := range out.Imported {
		s.embedJobAsync(j)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// fetchConnectorPosting accepts only connector keys, with network access confined to the
// configured connector implementation. Feeds resolve jobs from their current local cache.
func (s *Server) fetchConnectorPosting(ctx context.Context, source, board, id string) (connectors.Posting, error) {
	switch source {
	case "greenhouse":
		if s.gh == nil {
			return connectors.Posting{}, notImplemented()
		}
		p, err := s.gh.FetchJob(ctx, board, id)
		p.Source = "greenhouse"
		return p, err
	case "lever":
		if s.lever != nil {
			return s.lever.FetchJob(ctx, board, id)
		}
		return lever.NewClient().FetchJob(ctx, board, id)
	case "ashby":
		if s.ashby != nil {
			return s.ashby.FetchJob(ctx, board, id)
		}
		return ashby.NewClient().FetchJob(ctx, board, id)
	}
	if ats.Is(source) {
		return s.atsClient(source).FetchJob(ctx, board, id)
	}
	if feeds.Is(source) {
		if p, found := s.feedClient().Find(source, id); found {
			return p, nil
		}
	}
	return connectors.Posting{}, ats.ErrNotFound
}

// jobFromPosting builds the job saved for a Greenhouse posting: the posting's own fields, with the
// parser's skills and requirements, and its inferred values only where the posting has none.
func (s *Server) jobFromPosting(p connectors.Posting) models.Job {
	src := p.Source
	if src == "" {
		src = "greenhouse"
	}
	j := models.Job{
		CompanyName:   p.CompanyName,
		PositionTitle: p.PositionTitle,
		Source:        src,
		ExternalID:    &p.ExternalID,
		Board:         &p.Board,
		CompanyURL:    p.CompanyURL,
		RawText:       &p.RawText,
	}
	if p.ListingURL != "" {
		j.ListingURL = &p.ListingURL
	}
	if p.Location != "" {
		j.Location = &p.Location
	}
	mode := greenhouse.WorkMode(p.Location, p.PositionTitle)
	if described := parser.DescribedMode(p.RawText); mode == connectors.WorkModeOnSite && described != "" {
		mode = described
	}
	j.WorkMode = &mode
	applyParse(&j, s.parse(p.RawText))
	if j.CompanyName == "" {
		j.CompanyName = greenhouse.CompanyFor(p.Board)
	}
	if j.CompanyName == "" {
		j.CompanyName = p.Board
	}
	if j.PositionTitle == "" {
		j.PositionTitle = "Untitled job"
	}
	return j
}

func hybridDaysOver(p connectors.Posting, maxDays int) bool {
	return connectors.HybridDaysOver(p, maxDays)
}
