// Package feeds reads job aggregators: Arbeitnow, Remotive and Himalayas, which need no key, and USAJOBS and
// Adzuna, which need a free key each person gets for themselves. The keyless feeds are read whole, at most
// once every six hours (Remotive asks for no more than four reads a day), and searched in memory. USAJOBS and
// Adzuna are searched by the words asked for and each answer is kept for an hour.
//
// Every posting links back to the feed's own page and names the feed as its source, as their terms ask.
package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/textclean"
)

const (
	Arbeitnow = "arbeitnow"
	Remotive  = "remotive"
	Himalayas = "himalayas"
	USAJobs   = "usajobs"
	Adzuna    = "adzuna"

	userAgent = "fistbump/0.6 (local job application assistant)"
	timeout   = 15 * time.Second
	maxBody   = 24 << 20
	wholeTTL  = 6 * time.Hour
	queryTTL  = time.Hour
)

var (
	// ErrNeedsKey means a feed that needs a free key has none yet; the message says where to get one.
	ErrNeedsKey    = errors.New("This source needs a free key. Add it in Settings → Job sources.")
	ErrBadKey      = errors.New("The key for this source was refused. Check it in Settings → Job sources.")
	ErrRateLimited = errors.New("This source is limiting requests")
	ErrUpstream    = errors.New("Job source request failed")
)

// Sources lists the feeds in the order the app shows them.
var Sources = []string{Remotive, Arbeitnow, Himalayas, USAJobs, Adzuna}

var labels = map[string]string{Arbeitnow: "Arbeitnow", Remotive: "Remotive", Himalayas: "Himalayas", USAJobs: "USAJOBS", Adzuna: "Adzuna"}

func Label(source string) string { return labels[source] }
func Is(source string) bool      { _, ok := labels[source]; return ok }

// NeedsKey is true for the feeds a person must add a key for.
func NeedsKey(source string) bool { return source == USAJobs || source == Adzuna }

// Keys are the person's own keys. A feed whose keys are empty is not searched.
type Keys struct {
	USAJobsKey, USAJobsEmail string
	AdzunaID, AdzunaKey      string
	AdzunaCountry            string // two letters; "us" when empty
}

// Has reports whether the keys needed for source are present.
func (k Keys) Has(source string) bool {
	switch source {
	case USAJobs:
		return strings.TrimSpace(k.USAJobsKey) != "" && strings.TrimSpace(k.USAJobsEmail) != ""
	case Adzuna:
		return strings.TrimSpace(k.AdzunaID) != "" && strings.TrimSpace(k.AdzunaKey) != ""
	}
	return true
}

// Request is what a keyed feed is asked: the words and the place. The keyless feeds ignore it.
type Request struct {
	Keywords []string
	Location string
	Keys     Keys
}

type kept struct {
	postings []connectors.Posting
	at       time.Time
	expires  time.Time
}

// Client reads the feeds. Hosts can be replaced in tests through the Hosts map.
type Client struct {
	HTTP  *http.Client
	Hosts map[string]string // source -> base URL override (scheme and host)

	mu    sync.Mutex
	cache map[string]kept
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: timeout, Transport: outbound.Labeled("Job feeds", nil)}}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: timeout, Transport: outbound.Labeled("Job feeds", nil)}
}

func (c *Client) host(source, def string) string {
	if h := c.Hosts[source]; h != "" {
		return strings.TrimRight(h, "/")
	}
	return def
}

// Clear forgets everything read.
func (c *Client) Clear() error {
	c.mu.Lock()
	c.cache = nil
	c.mu.Unlock()
	return nil
}

// FetchedAt says when a source was last read, for the "checked" line; zero when it has not been.
func (c *Client) FetchedAt(source string) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	var latest time.Time
	for key, k := range c.cache {
		if strings.HasPrefix(key, source+"|") && k.at.After(latest) {
			latest = k.at
		}
	}
	return latest
}

// Fetch returns a feed's postings for the request. Answers come from memory while they are fresh.
func (c *Client) Fetch(ctx context.Context, source string, req Request) ([]connectors.Posting, error) {
	if !Is(source) {
		return nil, fmt.Errorf("%w: unknown source %q", ErrUpstream, source)
	}
	if !req.Keys.Has(source) {
		return nil, ErrNeedsKey
	}
	key, ttl := source+"|", wholeTTL
	if NeedsKey(source) {
		key += strings.ToLower(strings.Join(req.Keywords, ",")) + "|" + strings.ToLower(strings.TrimSpace(req.Location))
		ttl = queryTTL
	}
	c.mu.Lock()
	if k, ok := c.cache[key]; ok && time.Now().Before(k.expires) {
		c.mu.Unlock()
		return k.postings, nil
	}
	c.mu.Unlock()

	var (
		out []connectors.Posting
		err error
	)
	switch source {
	case Arbeitnow:
		out, err = c.arbeitnow(ctx)
	case Remotive:
		out, err = c.remotive(ctx)
	case Himalayas:
		out, err = c.himalayas(ctx)
	case USAJobs:
		out, err = c.usajobs(ctx, req)
	case Adzuna:
		out, err = c.adzuna(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]kept{}
	}
	now := time.Now()
	c.cache[key] = kept{postings: out, at: now, expires: now.Add(ttl)}
	c.mu.Unlock()
	return out, nil
}

// Find returns a kept posting by its id, so a result can be saved without asking the feed again.
func (c *Client) Find(source, id string) (connectors.Posting, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, k := range c.cache {
		if !strings.HasPrefix(key, source+"|") {
			continue
		}
		for _, p := range k.postings {
			if p.ExternalID == id {
				return p, true
			}
		}
	}
	return connectors.Posting{}, false
}

// Check makes one real request, ignoring what is kept, to see that a feed answers and its keys are accepted.
// It reports how many postings came back.
func (c *Client) Check(ctx context.Context, source string, keys Keys) (int, error) {
	if !Is(source) {
		return 0, fmt.Errorf("%w: unknown source %q", ErrUpstream, source)
	}
	if !keys.Has(source) {
		return 0, ErrNeedsKey
	}
	probe := New0(c)
	list, err := probe.Fetch(ctx, source, Request{Keywords: []string{"engineer"}, Keys: keys})
	return len(list), err
}

// New0 is a client that shares c's settings but none of what c has kept.
func New0(c *Client) *Client { return &Client{HTTP: c.HTTP, Hosts: c.Hosts} }

// Cached returns a fresh kept answer without any request.
func (c *Client) Cached(source string, req Request) ([]connectors.Posting, bool) {
	key := source + "|"
	if NeedsKey(source) {
		key += strings.ToLower(strings.Join(req.Keywords, ",")) + "|" + strings.ToLower(strings.TrimSpace(req.Location))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.cache[key]
	if !ok || !time.Now().Before(k.expires) {
		return nil, false
	}
	return k.postings, true
}

func (c *Client) get(ctx context.Context, endpoint string, headers map[string]string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrBadKey
	case http.StatusTooManyRequests:
		return fmt.Errorf("%w: %w", ErrUpstream, ErrRateLimited)
	default:
		return fmt.Errorf("%w: HTTP %d", ErrUpstream, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return fmt.Errorf("%w: reading response: %v", ErrUpstream, err)
	}
	if len(body) > maxBody {
		return fmt.Errorf("%w: response too large", ErrUpstream)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%w: decoding response: %v", ErrUpstream, err)
	}
	return nil
}

// ---------- shared ----------

func mode(remote bool, hint string) string {
	if remote {
		return connectors.WorkModeRemote
	}
	h := strings.ToLower(hint)
	switch {
	case strings.Contains(h, "remote"), strings.Contains(h, "anywhere"), strings.Contains(h, "worldwide"):
		return connectors.WorkModeRemote
	case strings.Contains(h, "hybrid"):
		return connectors.WorkModeHybrid
	}
	return connectors.WorkModeOnSite
}

func build(source, id, company, title, loc, link string, updated time.Time, remote bool, body string) connectors.Posting {
	title, n1 := textclean.StripInvisible(strings.TrimSpace(title))
	loc, n2 := textclean.StripInvisible(strings.TrimSpace(loc))
	text, n3 := textclean.StripInvisible(strings.TrimSpace(body))
	return connectors.Posting{
		Source: source, ExternalID: id, Board: source, CompanyName: strings.TrimSpace(company), PositionTitle: title, Location: loc,
		ListingURL: link, UpdatedAt: updated.UTC(), RawText: strings.TrimSpace(text), WorkMode: mode(remote, loc+" "+title),
		Dropped: connectors.Dropped{InvisibleChars: n1 + n2 + n3},
	}
}

func httpsOnly(link string) string {
	if strings.HasPrefix(strings.TrimSpace(link), "https://") {
		return strings.TrimSpace(link)
	}
	return ""
}

func epoch(v json.Number) time.Time {
	n, err := strconv.ParseInt(v.String(), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	if n > 1e12 { // milliseconds
		n /= 1000
	}
	return time.Unix(n, 0).UTC()
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// ---------- Arbeitnow ----------

func (c *Client) arbeitnow(ctx context.Context) ([]connectors.Posting, error) {
	var out []connectors.Posting
	for page := 1; page <= 2; page++ {
		var doc struct {
			Data []struct {
				Slug        string      `json:"slug"`
				CompanyName string      `json:"company_name"`
				Title       string      `json:"title"`
				Description string      `json:"description"`
				URL         string      `json:"url"`
				Location    string      `json:"location"`
				Remote      bool        `json:"remote"`
				CreatedAt   json.Number `json:"created_at"`
			} `json:"data"`
		}
		err := c.get(ctx, fmt.Sprintf("%s/api/job-board-api?page=%d", c.host(Arbeitnow, "https://www.arbeitnow.com"), page), nil, &doc)
		if err != nil {
			if page > 1 {
				break
			}
			return nil, err
		}
		for _, j := range doc.Data {
			link := httpsOnly(j.URL)
			if link == "" {
				continue
			}
			out = append(out, build(Arbeitnow, j.Slug, j.CompanyName, j.Title, j.Location, link, epoch(j.CreatedAt), j.Remote, joinHead(j.Title, htmlText(j.Description))))
		}
		if len(doc.Data) < 100 {
			break
		}
	}
	return out, nil
}

// ---------- Remotive ----------

func (c *Client) remotive(ctx context.Context) ([]connectors.Posting, error) {
	var doc struct {
		Jobs []struct {
			ID                        json.Number `json:"id"`
			URL                       string      `json:"url"`
			Title                     string      `json:"title"`
			CompanyName               string      `json:"company_name"`
			Category                  string      `json:"category"`
			Salary                    string      `json:"salary"`
			PublicationDate           string      `json:"publication_date"`
			CandidateRequiredLocation string      `json:"candidate_required_location"`
			Description               string      `json:"description"`
		} `json:"jobs"`
	}
	if err := c.get(ctx, c.host(Remotive, "https://remotive.com")+"/api/remote-jobs", nil, &doc); err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(doc.Jobs))
	for _, j := range doc.Jobs {
		link := httpsOnly(j.URL)
		if link == "" {
			continue
		}
		loc := j.CandidateRequiredLocation
		if loc == "" {
			loc = "Remote"
		}
		body := joinHead(j.Title, j.Category, j.Salary, htmlText(j.Description))
		p := build(Remotive, j.ID.String(), j.CompanyName, j.Title, loc, link, parseTime(j.PublicationDate), true, body)
		out = append(out, p)
	}
	return out, nil
}

// ---------- Himalayas ----------

func (c *Client) himalayas(ctx context.Context) ([]connectors.Posting, error) {
	var out []connectors.Posting
	cursor := ""
	for page := 0; page < 3; page++ {
		var doc struct {
			NextCursor string `json:"nextCursor"`
			Jobs       []struct {
				Title, CompanyName, Description, ApplicationLink, GUID, EmploymentType string
				MinSalary, MaxSalary                                                   *float64
				SalaryPeriod, Currency                                                 string
				LocationRestrictions                                                   []string
				PubDate                                                                json.Number `json:"pubDate"`
				Categories                                                             []string
			} `json:"jobs"`
		}
		endpoint := c.host(Himalayas, "https://himalayas.app") + "/jobs/api?limit=100"
		if cursor != "" {
			endpoint += "&cursor=" + url.QueryEscape(cursor)
		}
		if err := c.get(ctx, endpoint, nil, &doc); err != nil {
			if page > 0 {
				break
			}
			return nil, err
		}
		for _, j := range doc.Jobs {
			link := httpsOnly(j.ApplicationLink)
			if link == "" {
				link = httpsOnly(j.GUID)
			}
			if link == "" {
				continue
			}
			loc := "Remote"
			if len(j.LocationRestrictions) > 0 {
				loc = "Remote, " + strings.Join(j.LocationRestrictions, ", ")
			}
			p := build(Himalayas, link, j.CompanyName, j.Title, loc, link, epoch(j.PubDate), true,
				joinHead(j.Title, strings.Join(j.Categories, ", "), htmlText(j.Description)))
			if j.MinSalary != nil && j.MaxSalary != nil && strings.EqualFold(j.SalaryPeriod, "annual") && (j.Currency == "" || strings.EqualFold(j.Currency, "USD")) {
				p.PayMin, p.PayMax = int(*j.MinSalary), int(*j.MaxSalary)
			}
			out = append(out, p)
		}
		if doc.NextCursor == "" || len(doc.Jobs) == 0 {
			break
		}
		cursor = doc.NextCursor
	}
	return out, nil
}

// ---------- USAJOBS ----------

func (c *Client) usajobs(ctx context.Context, req Request) ([]connectors.Posting, error) {
	q := url.Values{}
	if len(req.Keywords) > 0 {
		q.Set("Keyword", strings.Join(req.Keywords, " "))
	}
	if loc := strings.TrimSpace(req.Location); loc != "" {
		q.Set("LocationName", loc)
	}
	q.Set("ResultsPerPage", "50")
	var doc struct {
		SearchResult struct {
			Items []struct {
				Matched struct {
					PositionID, PositionTitle, PositionURI, PositionLocationDisplay, OrganizationName, DepartmentName, QualificationSummary string
					ApplyURI                                                                                                                []string
					PublicationStartDate                                                                                                    string
					Remuneration                                                                                                            []struct {
						MinimumRange, MaximumRange, RateIntervalCode string
					} `json:"PositionRemuneration"`
					UserArea struct {
						Details struct {
							JobSummary, MajorDuties, Requirements, Education string
							RemoteIndicator                                  bool
						}
					}
				} `json:"MatchedObjectDescriptor"`
			} `json:"SearchResultItems"`
		}
	}
	err := c.get(ctx, c.host(USAJobs, "https://data.usajobs.gov")+"/api/search?"+q.Encode(), map[string]string{
		"Authorization-Key": strings.TrimSpace(req.Keys.USAJobsKey), "User-Agent": strings.TrimSpace(req.Keys.USAJobsEmail),
	}, &doc)
	if err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(doc.SearchResult.Items))
	for _, it := range doc.SearchResult.Items {
		m := it.Matched
		link := httpsOnly(m.PositionURI)
		if link == "" {
			continue
		}
		d := m.UserArea.Details
		body := joinHead(m.PositionTitle, m.OrganizationName+", "+m.DepartmentName, d.JobSummary, "Major duties\n"+d.MajorDuties, "Requirements\n"+d.Requirements, m.QualificationSummary)
		p := build(USAJobs, m.PositionID, m.OrganizationName, m.PositionTitle, m.PositionLocationDisplay, link, parseTime(m.PublicationStartDate), d.RemoteIndicator, body)
		for _, r := range m.Remuneration {
			if strings.EqualFold(r.RateIntervalCode, "Per Year") {
				lo, _ := strconv.ParseFloat(r.MinimumRange, 64)
				hi, _ := strconv.ParseFloat(r.MaximumRange, 64)
				p.PayMin, p.PayMax = int(lo), int(hi)
				break
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// ---------- Adzuna ----------

func (c *Client) adzuna(ctx context.Context, req Request) ([]connectors.Posting, error) {
	country := strings.ToLower(strings.TrimSpace(req.Keys.AdzunaCountry))
	if len(country) != 2 {
		country = "us"
	}
	q := url.Values{}
	q.Set("app_id", strings.TrimSpace(req.Keys.AdzunaID))
	q.Set("app_key", strings.TrimSpace(req.Keys.AdzunaKey))
	q.Set("results_per_page", "50")
	q.Set("content-type", "application/json")
	if len(req.Keywords) > 0 {
		q.Set("what_or", strings.Join(req.Keywords, " "))
	}
	if loc := strings.TrimSpace(req.Location); loc != "" {
		q.Set("where", loc)
	}
	var doc struct {
		Results []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			Description string `json:"description"`
			RedirectURL string `json:"redirect_url"`
			Created     string `json:"created"`
			Company     struct {
				DisplayName string `json:"display_name"`
			} `json:"company"`
			Location struct {
				DisplayName string `json:"display_name"`
			} `json:"location"`
			SalaryMin         float64     `json:"salary_min"`
			SalaryMax         float64     `json:"salary_max"`
			SalaryIsPredicted json.Number `json:"salary_is_predicted"`
		} `json:"results"`
	}
	endpoint := c.host(Adzuna, "https://api.adzuna.com") + "/v1/api/jobs/" + country + "/search/1?" + q.Encode()
	if err := c.get(ctx, endpoint, nil, &doc); err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(doc.Results))
	for _, j := range doc.Results {
		link := httpsOnly(j.RedirectURL)
		if link == "" {
			continue
		}
		// Adzuna gives only a snippet of each description; the full posting opens on the employer's page.
		p := build(Adzuna, j.ID, j.Company.DisplayName, j.Title, j.Location.DisplayName, link, parseTime(j.Created), false, joinHead(j.Title, htmlText(j.Description)))
		if country == "us" && j.SalaryIsPredicted.String() != "1" {
			p.PayMin, p.PayMax = int(j.SalaryMin), int(j.SalaryMax)
		}
		out = append(out, p)
	}
	return out, nil
}

// ---------- text ----------

func joinHead(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && p != "," {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "\n\n")
}

func htmlText(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	src = html.UnescapeString(src)
	// Arbeitnow double-escapes its markup, so a second pass is needed when tags are still escaped.
	if !strings.Contains(src, "<") && strings.Contains(src, "&lt;") {
		src = html.UnescapeString(src)
	}
	nodes, err := xhtml.ParseFragment(strings.NewReader(src), &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		return ""
	}
	var b strings.Builder
	endLine := func() {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
	}
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		switch n.Type {
		case xhtml.TextNode:
			b.WriteString(n.Data)
		case xhtml.ElementNode:
			switch n.DataAtom {
			case atom.Script, atom.Style, atom.Svg, atom.Noscript:
				return
			case atom.Br:
				b.WriteByte('\n')
				return
			case atom.Li:
				endLine()
				b.WriteString("- ")
			case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Ul, atom.Ol:
				endLine()
			}
			for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
				walk(ch)
			}
			switch n.DataAtom {
			case atom.P, atom.Li, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Ul, atom.Ol:
				endLine()
			}
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return strings.TrimSpace(b.String())
}
