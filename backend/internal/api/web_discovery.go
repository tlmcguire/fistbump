package api

import (
	"context"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
)

// webDiscoverySource keeps its original stored ID so older saved searches and schedules still select it.
const webDiscoverySource = "brave_web"
const webSearchURL = "https://html.duckduckgo.com/html/"

var duckResultLink = regexp.MustCompile(`class="result__a"[^>]*href="([^"]+)"`)

// webSearchLinks asks DuckDuckGo's keyless HTML results page for public links. It returns result URLs only.
func (s *Server) webSearchLinks(ctx context.Context, terms string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, webSearchURL+"?"+url.Values{"q": {terms}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Fistbump)")
	req.Header.Set("Accept", "text/html")
	client := s.webHTTP
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second, Transport: outbound.Labeled("Web search", nil), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, unavailable("DuckDuckGo could not be reached.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, unavailable("DuckDuckGo did not return results. It may be limiting automated requests; try again later.")
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil, unavailable("DuckDuckGo returned an unreadable result.")
	}
	var links []string
	for _, m := range duckResultLink.FindAllStringSubmatch(string(page), -1) {
		raw := html.UnescapeString(m[1])
		if strings.HasPrefix(raw, "//") {
			raw = "https:" + raw
		}
		u, err := url.Parse(raw)
		if err != nil {
			continue
		}
		if target := u.Query().Get("uddg"); target != "" {
			raw = target
		}
		links = append(links, raw)
		if len(links) == 20 {
			break
		}
	}
	return links, nil
}

func webDiscoveryTerms(q connectors.Query) string {
	parts := make([]string, 0, len(q.Keywords))
	for _, title := range q.Keywords {
		if title = strings.Trim(strings.TrimSpace(title), `"`); title != "" {
			parts = append(parts, `"`+strings.ReplaceAll(title, `"`, "")+`"`)
		}
		if len(parts) == 4 {
			break
		}
	}
	title := strings.Join(parts, " OR ")
	if title == "" {
		title = strings.TrimSpace(q.TitleExpression)
	}
	if len(parts) > 1 {
		title = "(" + title + ")"
	}
	query := strings.TrimSpace(strings.Join([]string{title, q.Company, q.Location, "careers jobs"}, " "))
	for len(query) > 550 {
		_, last := utf8.DecodeLastRuneInString(query)
		query = query[:len(query)-last]
	}
	words := strings.Fields(query)
	return strings.Join(words[:min(len(words), 70)], " ")
}

func (s *Server) searchVerifiedWeb(ctx context.Context, q connectors.Query) (connectors.SearchResult, error) {
	result := noCompanyResult(q)
	result.BoardsTotal = 1
	if q.CachedOnly {
		return result, nil
	}
	if len(q.Categories) > 0 || len(q.Boards) > 0 {
		return result, validationFailed("Web discovery does not support company board or industry filters.")
	}
	if len(q.Keywords) == 0 && strings.TrimSpace(q.Company) == "" && strings.TrimSpace(q.TitleExpression) == "" {
		return result, validationFailed("Enter a job title or company to include public web discovery.")
	}
	links, err := s.webSearchLinks(ctx, webDiscoveryTerms(q))
	if err != nil {
		return result, err
	}
	result.BoardsSearched, result.PostingsScanned = 1, len(links)

	type candidate struct{ source, board, id string }
	checked := map[candidate]bool{}
	var targets []candidate
	for _, raw := range links {
		link, err := url.Parse(raw)
		if err != nil || link.Scheme != "https" || link.User != nil || link.Port() != "" {
			continue
		}
		source, board, id := catalogConnectorLink(raw)
		key := candidate{source, board, id}
		if source == "" || checked[key] {
			continue
		}
		checked[key] = true
		targets = append(targets, key)
	}
	type lookupResult struct {
		position int
		posting  connectors.Posting
	}
	results := make(chan lookupResult, len(targets))
	lookup, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	workers := make(chan struct{}, 4)
	for index, target := range targets {
		go func() {
			select {
			case workers <- struct{}{}:
				defer func() { <-workers }()
			case <-lookup.Done():
				results <- lookupResult{position: index}
				return
			}
			p, err := s.fetchConnectorPosting(lookup, target.source, target.board, target.id)
			if err != nil || p.ExternalID == "" || p.PositionTitle == "" {
				results <- lookupResult{position: index}
				return
			}
			p.Source, p.Board = target.source, target.board
			p.DiscoverySource, p.VerificationStatus = webDiscoverySource, "open"
			if p.PayMax == 0 {
				greenhouse.ParsePay(p.RawText, p.Location).Apply(&p)
			}
			results <- lookupResult{index, p}
		}()
	}

	var matched []connectors.Posting
	verified := 0
	until := time.Now().UTC().AddDate(0, 0, -q.PostedWithin)
	company := strings.ToLower(strings.TrimSpace(q.Company))
	responses := make([]connectors.Posting, len(targets))
	for range targets {
		response := <-results
		responses[response.position] = response.posting
	}
	for _, p := range responses {
		if p.ExternalID == "" {
			continue
		}
		verified++
		if !strings.Contains(strings.ToLower(p.CompanyName), company) ||
			!greenhouse.LevelOK(greenhouse.Level(p.PositionTitle), q.Level) || !customPostingMatches(p, q, until) {
			continue
		}
		if q.FitOf != nil {
			p.Fit = q.FitOf(p.RawText)
		}
		if q.RateOf != nil {
			p.Ratings = q.RateOf(p)
		}
		if q.FitOK(p.Fit) && q.RatingsOK(p.Ratings) {
			matched = append(matched, p)
		}
	}
	result.WebVerified = verified
	result.Partial = verified < len(targets) || len(links) == 20
	finishCustom(ctx, &result, matched, q, nil)
	return result, nil
}
