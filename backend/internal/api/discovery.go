package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
)

type communityListing struct {
	connectors.Posting
	ID      string `json:"id"`
	Added   string `json:"added"`
	Closes  string `json:"closes_at"`
	Expires string `json:"expires_at"`
}

var communityHTTP = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     outbound.Labeled("Community relay", nil),
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func fetchCommunity(ctx context.Context) ([]communityListing, error) {
	root := strings.TrimRight(strings.TrimSpace(os.Getenv("FISTBUMP_RELAY_URL")), "/")
	if root == "" {
		root = "https://fistbump-relay.tymcg.workers.dev"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, root+"/v1/listings", nil)
	if err != nil {
		return nil, err
	}
	resp, err := communityHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("community relay returned an error")
	}
	var result struct {
		Listings []communityListing `json:"listings"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result)
	return result.Listings, err
}

func (s *Server) communitySearch(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	result := noCompanyResult(q)
	result.BoardsTotal = 1
	if q.CachedOnly {
		return result, nil
	}
	load := s.communityListings
	if load == nil {
		load = fetchCommunity
	}
	listings, err := load(ctx)
	if err != nil {
		return result, unavailable("Community listings could not be reached.")
	}
	result.BoardsSearched, result.PostingsScanned = 1, len(listings)
	now := time.Now()
	oldest := now.AddDate(0, 0, -q.PostedWithin)
	today := now.UTC().Format(time.DateOnly)
	matched := make([]connectors.Posting, 0)
	for _, listing := range listings {
		if listing.ID == "" || listing.Closes != "" && listing.Closes < today || listing.Expires != "" && listing.Expires < today {
			continue
		}
		p := listing.Posting
		p.ListingURL, err = canonicalCatalogURL(p.ListingURL)
		if err != nil {
			continue
		}
		p.Source, p.ExternalID, p.Board, p.CloseDate = "community", listing.ID, "", listing.Closes
		p.UpdatedAt, err = time.Parse(time.RFC3339, listing.Added)
		if err != nil {
			p.UpdatedAt, _ = time.Parse(time.DateOnly, listing.Added)
		}
		greenhouse.ParsePay(p.RawText, p.Location).Apply(&p)
		if q.Company != "" && !strings.Contains(strings.ToLower(p.CompanyName), strings.ToLower(strings.TrimSpace(q.Company))) {
			continue
		}
		if !greenhouse.LevelOK(greenhouse.Level(p.PositionTitle), q.Level) ||
			!customPostingMatches(p, q, oldest) {
			continue
		}
		if q.FitOf != nil && p.RawText != "" {
			p.Fit = q.FitOf(p.RawText)
		}
		if q.RateOf != nil && p.RawText != "" {
			p.Ratings = q.RateOf(p)
		}
		if q.FitOK(p.Fit) && q.RatingsOK(p.Ratings) {
			matched = append(matched, p)
		}
	}
	finishCustom(ctx, &result, uniqueDiscovery(matched), q, nil)
	return result, nil
}

func postingLinkIdentity(link string) string {
	if source, board, id := catalogConnectorLink(link); source != "" {
		return source + "/" + board + "/" + id
	}
	canonical, _ := canonicalCatalogURL(link)
	return canonical
}

func postingIdentity(p connectors.Posting) string {
	for _, link := range []string{p.ApplyURL, p.ListingURL} {
		if key := postingLinkIdentity(link); key != "" {
			return key
		}
	}
	if p.CatalogID != 0 {
		return "catalog/" + strconv.FormatInt(p.CatalogID, 10)
	}
	return p.Source + "/" + p.Board + "/" + p.ExternalID
}

// Only exact link identities are merged. A shared employer and title can represent
// several requisitions. The first copy retains its connector identity for saving.
func uniqueDiscovery(rows []connectors.Posting) []connectors.Posting {
	parents := make([]int, len(rows))
	aliases := make(map[string]int, len(rows))
	root := func(index int) int {
		for parents[index] != index {
			parents[index] = parents[parents[index]]
			index = parents[index]
		}
		return index
	}
	for i, p := range rows {
		parents[i] = i
		for _, key := range []string{postingIdentity(p), postingLinkIdentity(p.ListingURL)} {
			if key == "" {
				continue
			}
			if previous, exists := aliases[key]; exists {
				a, b := root(i), root(previous)
				parents[max(a, b)] = min(a, b)
			} else {
				aliases[key] = i
			}
		}
	}
	out := make([]connectors.Posting, 0, len(rows))
	index := make(map[int]int, len(rows))
	for i, p := range rows {
		parent := root(i)
		if at, exists := index[parent]; exists {
			origin := p.DiscoverySource
			if origin == "" {
				origin = p.Source
			}
			if !slices.Contains(out[at].AlsoListedOn, origin) && origin != "" && origin != out[at].Source && origin != out[at].DiscoverySource {
				out[at].AlsoListedOn = append(out[at].AlsoListedOn, origin)
			}
			if out[at].ApplyURL == "" {
				out[at].ApplyURL = p.ApplyURL
			}
			continue
		}
		p.Identity = postingIdentity(p)
		index[parent] = len(out)
		out = append(out, p)
	}
	return out
}

// Use a fixed per-source window so merged pagination does not reorder the
// previous page. It is wider than the public per-request page-size limit.
const discoverySourceWindow = 2 * connectors.MaxLimit

func (s *Server) discoverySearch(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	if q.DiscoveryToken != "" {
		return s.discoveryPages.get(ctx, q)
	}
	depth := q.DiscoveryDepth
	if depth == 0 {
		depth = discoverySourceWindow
	}
	type sourceResult struct {
		source string
		result connectors.SearchResult
		err    error
	}
	sources := []string{"native", "catalog"}
	if q.IncludeCommunity {
		sources = append(sources, "community")
	}
	sources = append(sources, q.DiscoveryFeeds...)
	channels := make([]chan sourceResult, len(sources))
	for i, source := range sources {
		channels[i] = make(chan sourceResult, 1)
		go func(ch chan sourceResult) {
			request := q
			request.Source, request.Offset, request.Limit = source, 0, depth
			request.DiscoveryFeeds, request.DiscoveryDepth = nil, 0
			if source == "native" {
				request.Source = ""
			}
			if feeds.Is(source) && (len(q.Categories) > 0 || len(q.Boards) > 0) {
				ch <- sourceResult{source: source, err: validationFailed("Job feeds do not support company board or industry filters")}
				return
			}
			sourceContext := ctx
			if source != "native" {
				sourceContext = connectors.WithProgress(ctx, nil)
			}
			if source == webDiscoverySource {
				result, err := s.searchVerifiedWeb(sourceContext, request)
				ch <- sourceResult{source, result, err}
				return
			}
			result, err := s.findPostings(sourceContext, request)
			ch <- sourceResult{source, result, err}
		}(channels[i])
	}
	result := noCompanyResult(q)
	var rows []connectors.Posting
	for _, ch := range channels {
		part := <-ch
		r := part.result
		coverage := connectors.SearchCoverage{Source: part.source, Scanned: r.PostingsScanned, Matched: r.Matched, Status: "complete"}
		if part.err != nil {
			coverage.Status = "unavailable"
			coverage.Note = "This source could not be searched."
			var response *apiError
			if errors.As(part.err, &response) && feeds.Is(part.source) {
				switch {
				case len(q.Categories) > 0 || len(q.Boards) > 0:
					coverage.Status, coverage.Note = "skipped", "This feed does not support board or industry filters."
				case !s.keys().Has(part.source):
					coverage.Status, coverage.Note = "needs setup", "Add a source key in Settings."
				case response.Message == feeds.ErrBadKey.Error():
					coverage.Status, coverage.Note = "needs setup", "Check this source's key in Settings."
				}
			}
			result.Errors = append(result.Errors, connectors.SearchError{Board: part.source, Message: coverage.Note})
		} else if r.HasMore || r.Partial || r.RateLimited || r.Matched > len(r.Postings) || len(r.Errors) > 0 {
			coverage.Status = "partial"
		}
		if part.source == webDiscoverySource {
			if part.err == nil {
				coverage.Note = fmt.Sprintf("%d of %d links verified on employer boards", r.WebVerified, r.PostingsScanned)
			} else {
				var response *apiError
				if errors.As(part.err, &response) {
					coverage.Note = response.Message
					if response.Status == http.StatusConflict {
						coverage.Status = "needs setup"
					}
				}
			}
		}
		result.Coverage = append(result.Coverage, coverage)
		result.Partial = result.Partial || coverage.Status != "complete"
		result.BoardsTotal += r.BoardsTotal
		result.BoardsSearched += r.BoardsSearched
		result.RateLimited = result.RateLimited || r.RateLimited
		result.PostingsScanned += r.PostingsScanned
		result.Errors = append(result.Errors, r.Errors...)
		for _, p := range r.Postings {
			if p.Source == "" {
				p.Source = "greenhouse"
			}
			rows = append(rows, p)
		}
	}
	if s.boostEnabled(ctx) {
		// Widen discovery with recently imported catalog listings the deterministic funnel
		// missed. Additive and bounded; the hard gates still apply inside.
		rows = append(rows, s.semanticRecall(ctx, q, rows)...)
	}
	unique := uniqueDiscovery(rows)
	// Same job on more than one source, found by similarity. Silent when no embedding model is
	// installed; deterministic ordering is untouched when nothing merges.
	unique = s.semanticDedupe(ctx, unique)
	if q.DiscoveryDepth == 0 {
		finishCustom(ctx, &result, unique, q, nil)
		return result, nil
	}
	full := q
	full.Offset, full.Limit = 0, len(unique)
	finishCustom(ctx, &result, unique, full, nil)
	if result.Matched > q.Limit {
		result.DiscoveryToken = s.discoveryPages.keep(ctx, q, result)
	}
	return discoveryResultPage(result, q), nil
}
