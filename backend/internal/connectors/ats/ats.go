// Package ats reads open postings from eight more applicant-tracking systems that publish a company's jobs
// without a key: Workable, SmartRecruiters, Recruitee, Personio, BambooHR, iCIMS, Teamtailor and Pinpoint. Like the Lever and
// Ashby connectors, each is read one company ("board") at a time, kept in memory for six hours, and
// searched only for boards the person watches or that are listed as seeds.
package ats

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/tlmcguire/fistbump/backend/internal/outbound"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/fx"
	"github.com/tlmcguire/fistbump/backend/internal/textclean"
)

const (
	Workable        = "workable"
	SmartRecruiters = "smartrecruiters"
	Recruitee       = "recruitee"
	Personio        = "personio"
	BambooHR        = "bamboohr"
	ICIMS           = "icims"
	Teamtailor      = "teamtailor"
	Pinpoint        = "pinpoint"

	userAgent  = "fistbump/0.6 (local job application assistant)"
	timeout    = 10 * time.Second
	maxBody    = 6 << 20
	listingTTL = 6 * time.Hour
	detailTTL  = 24 * time.Hour
	maxEnrich  = 25 // descriptions fetched for one page of results, for the boards whose list has none
)

var (
	ErrNotFound    = errors.New("Board not found")
	ErrRateLimited = errors.New("The job board is limiting requests")
	ErrUpstream    = errors.New("Job board request failed")
	ErrBadToken    = errors.New("Not a valid company board name")

	tokenRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)
)

// Sources lists the ATS names this package serves, in the order the app shows them.
var Sources = []string{Workable, SmartRecruiters, Recruitee, Personio, BambooHR, ICIMS, Teamtailor, Pinpoint}

var labels = map[string]string{Workable: "Workable", SmartRecruiters: "SmartRecruiters", Recruitee: "Recruitee", Personio: "Personio", BambooHR: "BambooHR", ICIMS: "iCIMS", Teamtailor: "Teamtailor", Pinpoint: "Pinpoint"}

// Label is the name the app shows for a source, or "" for one this package does not serve.
func Label(source string) string { return labels[source] }

// Is reports whether source is one of this package's.
func Is(source string) bool { _, ok := labels[source]; return ok }

// Board is a company's board on an ATS.
type Board struct{ Token, Company string }

// Seeds are boards that were read live and had open postings when they were added. They are searched only when
// the person picks that source, never in an "all sources" search.
var seeds = map[string][]Board{
	SmartRecruiters: {{"BoschGroup", "Bosch"}, {"Ubisoft2", "Ubisoft"}, {"NielsenIQ", "NielsenIQ"}, {"smartrecruiters", "SmartRecruiters"}},
	Recruitee:       {{"bunq", "bunq"}},
	// iCIMS boards are named by their career-site subdomain: the token is the whole label
	// before .icims.com, because the prefix a tenant picks (careers-, service-) is part of it.
	ICIMS: {
		{"careers-primehealthcare", "Prime Healthcare"},
		{"careers-communitymedical", "Community Health System"},
		{"careers-usu", "Utah State University"},
		{"service-princeton", "Princeton University"},
		{"careers-healthequity", "HealthEquity Inc."},
		{"careers-bosselman", "Bosselman"},
	},
}

// Seeds returns the seed boards for a source.
func Seeds(source string) []Board { return seeds[source] }

// CompanyFor returns a seed board's company name, or "".
func CompanyFor(source, token string) string {
	for _, b := range seeds[source] {
		if strings.EqualFold(b.Token, token) {
			return b.Company
		}
	}
	return ""
}

type entry struct {
	postings []connectors.Posting
	err      error
	at       time.Time
	expires  time.Time
}

// Client reads one ATS. The zero value is not usable; use NewClient.
type Client struct {
	Source string
	HTTP   *http.Client

	mu      sync.RWMutex
	cache   map[string]entry
	details map[string]detailEntry
}

type detailEntry struct {
	text    string
	posted  time.Time
	expires time.Time
}

func NewClient(source string) *Client {
	return &Client{Source: source, HTTP: &http.Client{Timeout: timeout, Transport: outbound.Labeled("Job search: "+source, nil)}}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: timeout, Transport: outbound.Labeled("Job search: "+c.Source, nil)}
}

// CachedBoard returns a fresh in-memory entry without a network request.
func (c *Client) CachedBoard(token string) ([]connectors.Posting, error, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.cache[strings.ToLower(token)]
	if !ok || !time.Now().Before(e.expires) {
		return nil, nil, false
	}
	return e.postings, e.err, true
}

func (c *Client) store(token string, postings []connectors.Posting, err error, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string]entry{}
	}
	now := time.Now()
	c.cache[strings.ToLower(token)] = entry{postings: postings, err: err, at: now, expires: now.Add(ttl)}
}

// BoardsStaleBefore returns boards read successfully whose copy is older than cutoff.
func (c *Client) BoardsStaleBefore(cutoff time.Time) []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var out []string
	for token, e := range c.cache {
		if e.err == nil && e.at.Before(cutoff) {
			out = append(out, token)
		}
	}
	return out
}

// Clear forgets everything read so far.
func (c *Client) Clear() error {
	c.mu.Lock()
	c.cache, c.details = nil, nil
	c.mu.Unlock()
	return nil
}

// ListBoard returns a company's open postings, from memory when it was read in the last six hours.
func (c *Client) ListBoard(ctx context.Context, token string) ([]connectors.Posting, error) {
	if !tokenRe.MatchString(token) {
		return nil, ErrBadToken
	}
	if postings, err, found := c.CachedBoard(token); found {
		return postings, err
	}
	var (
		out []connectors.Posting
		err error
	)
	switch c.Source {
	case Workable:
		out, err = c.listWorkable(ctx, token)
	case SmartRecruiters:
		out, err = c.listSmartRecruiters(ctx, token)
	case Recruitee:
		out, err = c.listRecruitee(ctx, token)
	case Personio:
		out, err = c.listPersonio(ctx, token)
	case BambooHR:
		out, err = c.listBamboo(ctx, token)
	case ICIMS:
		out, err = c.listICIMS(ctx, token)
	case Teamtailor:
		out, err = c.listTeamtailor(ctx, token)
	case Pinpoint:
		out, err = c.listPinpoint(ctx, token)
	default:
		return nil, fmt.Errorf("%w: unknown source %q", ErrUpstream, c.Source)
	}
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			c.store(token, nil, ErrNotFound, 30*time.Minute)
		}
		return nil, err
	}
	c.store(token, out, nil, listingTTL)
	return out, nil
}

func (c *Client) get(ctx context.Context, endpoint, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	res, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNotFound
	case http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w: %w", ErrUpstream, ErrRateLimited)
	default:
		// BambooHR answers an unknown company with a redirect to its marketing site
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("%w: HTTP %d", ErrUpstream, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%w: reading response: %v", ErrUpstream, err)
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("%w: response too large", ErrUpstream)
	}
	return body, nil
}

func (c *Client) getJSON(ctx context.Context, endpoint string, into any) error {
	body, err := c.get(ctx, endpoint, "application/json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%w: decoding response: %v", ErrUpstream, err)
	}
	return nil
}

// ---------- shared helpers ----------

func clean(s string) (string, int) { return textclean.StripInvisible(strings.TrimSpace(s)) }

func pretty(source, token string) string {
	if n := CompanyFor(source, token); n != "" {
		return n
	}
	words := strings.FieldsFunc(token, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	if len(words) == 0 {
		return token
	}
	return strings.Join(words, " ")
}

func workMode(remote, hybrid bool, hint string) string {
	switch {
	case remote:
		return connectors.WorkModeRemote
	case hybrid:
		return connectors.WorkModeHybrid
	}
	h := strings.ToLower(hint)
	switch {
	case strings.Contains(h, "remote"):
		return connectors.WorkModeRemote
	case strings.Contains(h, "hybrid"):
		return connectors.WorkModeHybrid
	}
	return connectors.WorkModeOnSite
}

var timeLayouts = []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05 MST", "2006-01-02T15:04:05", "2006-01-02"}

func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func joinText(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, "\n\n")
}

func finish(p connectors.Posting, raw string, extra int) connectors.Posting {
	text, n := textclean.StripInvisible(strings.TrimSpace(raw))
	p.RawText = strings.TrimSpace(text)
	p.Dropped = connectors.Dropped{InvisibleChars: n + extra}
	return p
}

// ---------- Workable ----------

func (c *Client) listWorkable(ctx context.Context, token string) ([]connectors.Posting, error) {
	var doc struct {
		Name string `json:"name"`
		Jobs []struct {
			Title       string `json:"title"`
			Shortcode   string `json:"shortcode"`
			Department  string `json:"department"`
			URL         string `json:"url"`
			ShortLink   string `json:"shortlink"`
			City        string `json:"city"`
			State       string `json:"state"`
			Country     string `json:"country"`
			Telecommute bool   `json:"telecommuting"`
			PublishedOn string `json:"published_on"`
			CreatedAt   string `json:"created_at"`
			Description string `json:"description"`
			Employment  string `json:"employment_type"`
		} `json:"jobs"`
	}
	if err := c.getJSON(ctx, "https://apply.workable.com/api/v1/widget/accounts/"+url.PathEscape(token)+"?details=true", &doc); err != nil {
		return nil, err
	}
	company := strings.TrimSpace(doc.Name)
	if company == "" {
		company = pretty(Workable, token)
	}
	out := make([]connectors.Posting, 0, len(doc.Jobs))
	for _, j := range doc.Jobs {
		title, n1 := clean(j.Title)
		loc, n2 := clean(strings.Join(nonEmpty(j.City, j.State, j.Country), ", "))
		link := strings.TrimSpace(j.URL)
		if !strings.HasPrefix(link, "https://") {
			link = strings.TrimSpace(j.ShortLink)
		}
		if !strings.HasPrefix(link, "https://") {
			link = "https://apply.workable.com/" + url.PathEscape(token) + "/j/" + url.PathEscape(j.Shortcode) + "/"
		}
		updated := parseTime(j.PublishedOn)
		if updated.IsZero() {
			updated = parseTime(j.CreatedAt)
		}
		out = append(out, finish(connectors.Posting{
			Source: Workable, ExternalID: j.Shortcode, Board: token, CompanyName: company, PositionTitle: title, Location: loc,
			ListingURL: link, UpdatedAt: updated, WorkMode: workMode(j.Telecommute, false, loc+" "+title),
		}, joinText(title, j.Department, htmlText(j.Description)), n1+n2))
	}
	return out, nil
}

// ---------- SmartRecruiters ----------

type srListing struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ReleasedDate string `json:"releasedDate"`
	Company      struct {
		Name string `json:"name"`
	} `json:"company"`
	Location struct {
		City, Region, Country, FullLocation string
		Remote, Hybrid                      bool
	} `json:"location"`
	Department struct {
		Label string `json:"label"`
	} `json:"department"`
	Function struct {
		Label string `json:"label"`
	} `json:"function"`
	Experience struct {
		Label string `json:"label"`
	} `json:"experienceLevel"`
	Employment struct {
		Label string `json:"label"`
	} `json:"typeOfEmployment"`
}

func (c *Client) listSmartRecruiters(ctx context.Context, token string) ([]connectors.Posting, error) {
	var out []connectors.Posting
	for offset := 0; offset < 300; { // three pages at most: a board that large is read by its first postings
		var page struct {
			TotalFound int         `json:"totalFound"`
			Content    []srListing `json:"content"`
		}
		endpoint := fmt.Sprintf("https://api.smartrecruiters.com/v1/companies/%s/postings?limit=100&offset=%d", url.PathEscape(token), offset)
		if err := c.getJSON(ctx, endpoint, &page); err != nil {
			if offset > 0 && !errors.Is(err, ErrNotFound) {
				return out, nil //keep what was read
			}
			return nil, err
		}
		for _, j := range page.Content {
			title, n1 := clean(j.Name)
			loc, n2 := clean(strings.NewReplacer(", ,", ",", ",,", ",").Replace(j.Location.FullLocation))
			if loc == "" {
				loc = strings.Join(nonEmpty(j.Location.City, j.Location.Region, strings.ToUpper(j.Location.Country)), ", ")
			}
			company := strings.TrimSpace(j.Company.Name)
			if company == "" {
				company = pretty(SmartRecruiters, token)
			}
			out = append(out, finish(connectors.Posting{
				Source: SmartRecruiters, ExternalID: j.ID, Board: token, CompanyName: company, PositionTitle: title, Location: loc,
				ListingURL: "https://jobs.smartrecruiters.com/" + url.PathEscape(token) + "/" + url.PathEscape(j.ID),
				UpdatedAt:  parseTime(j.ReleasedDate), WorkMode: workMode(j.Location.Remote, j.Location.Hybrid, loc),
			}, joinText(title, j.Department.Label, j.Function.Label, j.Experience.Label, j.Employment.Label), n1+n2))
		}
		offset += len(page.Content)
		if len(page.Content) == 0 || offset >= page.TotalFound {
			break
		}
	}
	return out, nil
}

// ---------- Recruitee ----------

func (c *Client) listRecruitee(ctx context.Context, token string) ([]connectors.Posting, error) {
	var doc struct {
		Offers []struct {
			ID           int64  `json:"id"`
			Slug         string `json:"slug"`
			Title        string `json:"title"`
			Description  string `json:"description"`
			Requirements string `json:"requirements"`
			Location     string `json:"location"`
			City         string `json:"city"`
			Country      string `json:"country"`
			Remote       bool   `json:"remote"`
			Hybrid       bool   `json:"hybrid"`
			CareersURL   string `json:"careers_url"`
			PublishedAt  string `json:"published_at"`
			CreatedAt    string `json:"created_at"`
			CompanyName  string `json:"company_name"`
			Department   string `json:"department"`
			Salary       struct {
				Min, Max float64
				Period   string
				Currency string
			} `json:"salary"`
		} `json:"offers"`
	}
	if err := c.getJSON(ctx, "https://"+url.PathEscape(token)+".recruitee.com/api/offers", &doc); err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(doc.Offers))
	for _, o := range doc.Offers {
		title, n1 := clean(o.Title)
		loc := o.Location
		if loc == "" {
			loc = strings.Join(nonEmpty(o.City, o.Country), ", ")
		}
		loc, n2 := clean(loc)
		company := strings.TrimSpace(o.CompanyName)
		if company == "" {
			company = pretty(Recruitee, token)
		}
		link := strings.TrimSpace(o.CareersURL)
		if !strings.HasPrefix(link, "https://") {
			link = "https://" + token + ".recruitee.com/o/" + url.PathEscape(o.Slug)
		}
		updated := parseTime(o.PublishedAt)
		if updated.IsZero() {
			updated = parseTime(o.CreatedAt)
		}
		p := connectors.Posting{
			Source: Recruitee, ExternalID: o.Slug, Board: token, CompanyName: company, PositionTitle: title, Location: loc,
			ListingURL: link, UpdatedAt: updated, WorkMode: workMode(o.Remote, o.Hybrid, loc+" "+title),
		}
		if strings.EqualFold(o.Salary.Period, "year") && o.Salary.Max > 0 {
			cur := strings.ToUpper(strings.TrimSpace(o.Salary.Currency))
			if cur == "" {
				cur = "USD"
			}
			p.PayRawMin, p.PayRawMax = fmt.Sprintf("%s %.0f", cur, o.Salary.Min), fmt.Sprintf("%s %.0f", cur, o.Salary.Max)
			if fx.Known(cur) {
				p.PayMin, _ = fx.ToUSD(o.Salary.Min, cur)
				p.PayMax, _ = fx.ToUSD(o.Salary.Max, cur)
				if cur != "USD" {
					p.PayCurrency, p.PayRateDate = cur, fx.Updated()
				}
			} else {
				// A salary in a currency the rate table does not know: shown as listed, left out of pay filters.
				p.PayUnknown = true
			}
		}
		out = append(out, finish(p, joinText(title, o.Department, htmlText(o.Description), htmlText(o.Requirements)), n1+n2))
	}
	return out, nil
}

// ---------- Personio ----------

type personioFeed struct {
	Positions []struct {
		ID           int64  `xml:"id"`
		Office       string `xml:"office"`
		Department   string `xml:"department"`
		Name         string `xml:"name"`
		Employment   string `xml:"employmentType"`
		Schedule     string `xml:"schedule"`
		CreatedAt    string `xml:"createdAt"`
		Descriptions []struct {
			Name  string `xml:"name"`
			Value string `xml:"value"`
		} `xml:"jobDescriptions>jobDescription"`
	} `xml:"position"`
}

func (c *Client) listPersonio(ctx context.Context, token string) ([]connectors.Posting, error) {
	body, err := c.get(ctx, "https://"+url.PathEscape(token)+".jobs.personio.de/xml?language=en", "application/xml")
	if err != nil {
		return nil, err
	}
	var feed personioFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("%w: decoding response: %v", ErrUpstream, err)
	}
	out := make([]connectors.Posting, 0, len(feed.Positions))
	for _, pos := range feed.Positions {
		title, n1 := clean(pos.Name)
		loc, n2 := clean(pos.Office)
		var parts []string
		for _, d := range pos.Descriptions {
			if text := htmlText(d.Value); text != "" {
				if h := strings.TrimSpace(d.Name); h != "" {
					text = h + "\n" + text
				}
				parts = append(parts, text)
			}
		}
		id := fmt.Sprint(pos.ID)
		out = append(out, finish(connectors.Posting{
			Source: Personio, ExternalID: id, Board: token, CompanyName: pretty(Personio, token), PositionTitle: title, Location: loc,
			ListingURL: "https://" + token + ".jobs.personio.de/job/" + id, UpdatedAt: parseTime(pos.CreatedAt),
			WorkMode: workMode(false, false, loc+" "+title),
		}, joinText(append([]string{title, pos.Department}, parts...)...), n1+n2))
	}
	return out, nil
}

// ---------- BambooHR ----------

func (c *Client) listBamboo(ctx context.Context, token string) ([]connectors.Posting, error) {
	var doc struct {
		Result []struct {
			ID         json.Number                           `json:"id"`
			Name       string                                `json:"jobOpeningName"`
			Department string                                `json:"departmentLabel"`
			Employment string                                `json:"employmentStatusLabel"`
			Remote     bool                                  `json:"isRemote"`
			Location   struct{ City, State string }          `json:"location"`
			ATS        struct{ City, State, Country string } `json:"atsLocation"`
		} `json:"result"`
	}
	if err := c.getJSON(ctx, "https://"+url.PathEscape(token)+".bamboohr.com/careers/list", &doc); err != nil {
		return nil, err
	}
	out := make([]connectors.Posting, 0, len(doc.Result))
	for _, j := range doc.Result {
		title, n1 := clean(j.Name)
		loc, n2 := clean(strings.Join(nonEmpty(j.Location.City, j.Location.State), ", "))
		if loc == "" {
			loc, n2 = clean(strings.Join(nonEmpty(j.ATS.City, j.ATS.State, j.ATS.Country), ", "))
		}
		id := j.ID.String()
		out = append(out, finish(connectors.Posting{
			Source: BambooHR, ExternalID: id, Board: token, CompanyName: pretty(BambooHR, token), PositionTitle: title, Location: loc,
			ListingURL: "https://" + token + ".bamboohr.com/careers/" + id, WorkMode: workMode(j.Remote, false, loc+" "+title),
		}, joinText(title, j.Department, j.Employment), n1+n2))
	}
	return out, nil
}

// ---------- iCIMS ----------

// iCIMS serves server-rendered career sites rather than a JSON API: the job list is HTML at
// /jobs/search, and each posting's detail page carries a schema.org JobPosting block. The
// markup is stable across tenants (iCIMS_JobCardItem cards, rel="next" pagination), so the
// connector reads it with the same defensive parsing as every other source here.
var (
	icimsCardLink  = regexp.MustCompile(`href="(https://[^"]+/jobs/(\d+)[^"]*)"`)
	icimsCardTitle = regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`)
	icimsFacility  = regexp.MustCompile(`(?s)field-label">Facility</span>\s*<span[^>]*>\s*(.*?)\s*</span>`)
	icimsSnippet   = regexp.MustCompile(`(?s)col-xs-12 description">(.*?)</div>`)
	icimsLocField  = regexp.MustCompile(`(?s)field-label">(?:Job )?Locations?</span>\s*</dt>\s*<dd[^>]*>\s*<span[^>]*>\s*(.*?)\s*</span>`)
	// Some tenants print the place as a flat header field instead of a dl row.
	icimsLocFlat  = regexp.MustCompile(`(?s)field-label">(?:Job )?Locations?</span>\s*<span[^>]*>\s*(.*?)\s*</span>`)
	icimsNextPage = regexp.MustCompile(`rel="next" href="([^"]+)"`)
	icimsJobPath  = regexp.MustCompile(`^/jobs/(\d+)(?:/|$)`)
	// The posted time, where the card shows one: a dl field on some tenants, a flat span on others.
	icimsPostedDL   = regexp.MustCompile(`(?s)Posted Date</dt>\s*<dd[^>]*>\s*<span[^>]*>\s*([^<]*)`)
	icimsPostedFlat = regexp.MustCompile(`(?s)field-label">Date Posted</span>\s*<span[^>]*>\s*([^<]*)`)
	icimsAgo        = regexp.MustCompile(`(\d+)\s+(seconds?|minutes?|hours?|days?|weeks?|months?|years?)\s+ago`)
	// Country-state-city, iCIMS's way of writing a place: "US-MI-Garden City".
	icimsPlace = regexp.MustCompile(`^([A-Z]{2})-([A-Z]{2})-(.+)$`)
	icimsLD    = regexp.MustCompile(`(?s)<script[^>]*application/ld\+json[^>]*>(.*?)</script>`)
)

// icimsLocation turns "US-MI-Garden City" into "Garden City, MI"; any other shape stands as written.
func icimsLocation(s string) string {
	if m := icimsPlace.FindStringSubmatch(s); m != nil {
		return m[3] + ", " + m[2]
	}
	return s
}

// icimsPosted reads the posting time the card prints. iCIMS shows a relative time ("5 days ago")
// rather than a date, so the reading is the site's own claim about age, made absolute here.
func icimsPosted(s string) time.Time {
	s = strings.ToLower(strings.TrimSpace(s))
	now := time.Now().UTC()
	switch s {
	case "today":
		return now
	case "yesterday":
		return now.AddDate(0, 0, -1)
	}
	if m := icimsAgo.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return time.Time{}
		}
		switch m[2] {
		case "second", "seconds":
			return now.Add(-time.Duration(n) * time.Second)
		case "minute", "minutes":
			return now.Add(-time.Duration(n) * time.Minute)
		case "hour", "hours":
			return now.Add(-time.Duration(n) * time.Hour)
		case "day", "days":
			return now.AddDate(0, 0, -n)
		case "week", "weeks":
			return now.AddDate(0, 0, -n*7)
		case "month", "months":
			return now.AddDate(0, -n, 0)
		case "year", "years":
			return now.AddDate(-n, 0, 0)
		}
	}
	return time.Time{}
}

func (c *Client) listICIMS(ctx context.Context, token string) ([]connectors.Posting, error) {
	var out []connectors.Posting
	endpoint := fmt.Sprintf("https://%s.icims.com/jobs/search?ss=1&in_iframe=1", url.PathEscape(token))
	for page := 0; page < 3; page++ { // three pages at most: a board that large is read by its first postings
		body, err := c.get(ctx, endpoint, "text/html")
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break // a later page failing leaves the first pages standing
		}
		postings, next := parseICIMSPage(string(body), token)
		out = append(out, postings...)
		if next = icimsSameSite(endpoint, next); next == "" {
			break
		}
		endpoint = next
	}
	return out, nil
}

// icimsSameSite resolves an address the page gave (a rel="next" link may be relative) against the page it came from,
// and returns it only when it stays on the same https career site. A page cannot send the reader to another host.
func icimsSameSite(from, ref string) string {
	if ref == "" {
		return ""
	}
	base, err := url.Parse(from)
	if err != nil {
		return ""
	}
	u, err := base.Parse(ref)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, base.Host) {
		return ""
	}
	return u.String()
}

// parseICIMSPage reads one page of the job list: the cards, plus the next page's address when
// the site offers one.
func parseICIMSPage(page, token string) (postings []connectors.Posting, next string) {
	for _, card := range strings.Split(page, "iCIMS_JobCardItem")[1:] {
		link := icimsCardLink.FindStringSubmatch(card)
		if link == nil {
			continue
		}
		// a listing links to its own career site and nowhere else
		if icimsSameSite("https://"+token+".icims.com/", html.UnescapeString(link[1])) == "" {
			continue
		}
		title, facility, snippet, loc := "", "", "", ""
		if m := icimsCardTitle.FindStringSubmatch(card); m != nil {
			title = htmlText(m[1])
		}
		if m := icimsFacility.FindStringSubmatch(card); m != nil {
			facility = strings.TrimSpace(html.UnescapeString(m[1]))
		}
		if m := icimsSnippet.FindStringSubmatch(card); m != nil {
			snippet = htmlText(m[1])
		}
		if m := icimsLocField.FindStringSubmatch(card); m != nil {
			loc = icimsLocation(strings.TrimSpace(html.UnescapeString(m[1])))
		}
		if loc == "" {
			if m := icimsLocFlat.FindStringSubmatch(card); m != nil {
				loc = icimsLocation(strings.TrimSpace(html.UnescapeString(m[1])))
			}
		}
		updated := time.Time{}
		if m := icimsPostedDL.FindStringSubmatch(card); m != nil {
			updated = icimsPosted(m[1])
		}
		if updated.IsZero() {
			if m := icimsPostedFlat.FindStringSubmatch(card); m != nil {
				updated = icimsPosted(m[1])
			}
		}
		// The listing's own link, iframe parameter and all: an iCIMS job page only renders
		// without the portal shell when it carries that parameter, so the link stands as given.
		listing := strings.TrimSpace(html.UnescapeString(link[1]))
		postings = append(postings, finish(connectors.Posting{
			Source: ICIMS, ExternalID: link[2], Board: token, CompanyName: pretty(ICIMS, token), PositionTitle: title, Location: loc,
			ListingURL: listing, UpdatedAt: updated, WorkMode: workMode(false, false, loc+" "+title),
		}, joinText(title, facility, snippet), 0))
	}
	if m := icimsNextPage.FindStringSubmatch(page); m != nil {
		next = strings.TrimSpace(html.UnescapeString(m[1]))
	}
	return postings, next
}

// icimsDetail reads a posting's detail page: the schema.org block carries the full description
// and the date the posting went up, which the list does not show. Some tenants wrap the block
// in a site graph, so a JobPosting node is looked for there too.
func icimsDetail(page string) (text string, posted time.Time) {
	m := icimsLD.FindStringSubmatch(page)
	if m == nil {
		return "", time.Time{}
	}
	var doc struct {
		Description string `json:"description"`
		DatePosted  string `json:"datePosted"`
		Graph       []struct {
			Type        string `json:"@type"`
			Description string `json:"description"`
			DatePosted  string `json:"datePosted"`
		} `json:"@graph"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &doc); err != nil {
		return "", time.Time{}
	}
	desc, stamp := doc.Description, doc.DatePosted
	if desc == "" {
		for _, node := range doc.Graph {
			if node.Type == "JobPosting" && node.Description != "" {
				desc, stamp = node.Description, node.DatePosted
				break
			}
		}
	}
	return htmlText(desc), parseTime(stamp)
}

// ---------- descriptions the list does not carry ----------

// NeedsEnrich is true for the sources whose list has no description.
func NeedsEnrich(source string) bool {
	return source == SmartRecruiters || source == BambooHR || source == ICIMS
}

// Enrich fills in the description of postings whose list entry carried none, at most maxEnrich of them, each kept
// for a day. It is meant for one page of already-matched results, so a search costs at most that many extra requests.
func (c *Client) Enrich(ctx context.Context, postings []connectors.Posting) []connectors.Posting {
	if !NeedsEnrich(c.Source) {
		return postings
	}
	out := append([]connectors.Posting(nil), postings...)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range out {
		if i >= maxEnrich {
			break
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if text, posted, err := c.detail(ctx, out[i].Board, out[i].ExternalID); err == nil {
				if text != "" {
					clean, n := textclean.StripInvisible(out[i].RawText + "\n\n" + text)
					out[i].RawText = strings.TrimSpace(clean)
					out[i].Dropped.InvisibleChars += n
				}
				// A source whose list carries no date learns one from the detail page.
				if !posted.IsZero() && out[i].UpdatedAt.IsZero() {
					out[i].UpdatedAt = posted
				}
			}
		}(i)
	}
	wg.Wait()
	return out
}

func (c *Client) detail(ctx context.Context, token, id string) (string, time.Time, error) {
	key := c.Source + "/" + strings.ToLower(token) + "/" + id
	c.mu.RLock()
	d, ok := c.details[key]
	c.mu.RUnlock()
	if ok && time.Now().Before(d.expires) {
		return d.text, d.posted, nil
	}
	var text string
	var posted time.Time
	switch c.Source {
	case SmartRecruiters:
		var doc struct {
			JobAd struct {
				Sections map[string]struct{ Title, Text string } `json:"sections"`
			} `json:"jobAd"`
		}
		if err := c.getJSON(ctx, "https://api.smartrecruiters.com/v1/companies/"+url.PathEscape(token)+"/postings/"+url.PathEscape(id), &doc); err != nil {
			return "", time.Time{}, err
		}
		var parts []string
		for _, name := range []string{"companyDescription", "jobDescription", "qualifications", "additionalInformation"} {
			if s, ok := doc.JobAd.Sections[name]; ok {
				if t := htmlText(s.Text); t != "" {
					if h := strings.TrimSpace(s.Title); h != "" {
						t = h + "\n" + t
					}
					parts = append(parts, t)
				}
			}
		}
		text = joinText(parts...)
	case BambooHR:
		var doc struct {
			Result struct {
				JobOpening struct {
					Description string `json:"description"`
				} `json:"jobOpening"`
			} `json:"result"`
		}
		if err := c.getJSON(ctx, "https://"+url.PathEscape(token)+".bamboohr.com/careers/"+url.PathEscape(id)+"/detail", &doc); err != nil {
			return "", time.Time{}, err
		}
		text = htmlText(doc.Result.JobOpening.Description)
	case ICIMS:
		// The iframe parameter is what makes iCIMS render a job page on its own; without it the
		// site answers its homepage shell.
		body, err := c.get(ctx, "https://"+url.PathEscape(token)+".icims.com/jobs/"+url.PathEscape(id)+"/job?in_iframe=1", "text/html")
		if err != nil {
			return "", time.Time{}, err
		}
		text, posted = icimsDetail(string(body))
	}
	c.mu.Lock()
	if c.details == nil {
		c.details = map[string]detailEntry{}
	}
	c.details[key] = detailEntry{text: text, posted: posted, expires: time.Now().Add(detailTTL)}
	c.mu.Unlock()
	return text, posted, nil
}

// ---------- links ----------

var (
	srLink       = regexp.MustCompile(`^/([A-Za-z0-9_-]+)/(\d{6,})`)
	workableLink = regexp.MustCompile(`^/([A-Za-z0-9_-]+)/j/([A-Za-z0-9]+)`)
)

// ParseLink recognizes a posting link on one of these ATSs and says which one, the board and the posting.
func ParseLink(raw string) (source, board, id string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", "", "", false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	path := u.EscapedPath()
	switch {
	case host == "jobs.smartrecruiters.com" || host == "careers.smartrecruiters.com":
		if m := srLink.FindStringSubmatch(path); m != nil {
			return SmartRecruiters, m[1], m[2], true
		}
	case host == "apply.workable.com":
		if m := workableLink.FindStringSubmatch(path); m != nil {
			return Workable, m[1], m[2], true
		}
	case strings.HasSuffix(host, ".recruitee.com"):
		if rest := strings.TrimPrefix(path, "/o/"); rest != path && rest != "" {
			return Recruitee, strings.TrimSuffix(host, ".recruitee.com"), strings.Trim(rest, "/"), true
		}
	case strings.HasSuffix(host, ".jobs.personio.de") || strings.HasSuffix(host, ".jobs.personio.com"):
		if rest := strings.TrimPrefix(path, "/job/"); rest != path && rest != "" {
			return Personio, strings.SplitN(host, ".", 2)[0], strings.Trim(rest, "/"), true
		}
	case strings.HasSuffix(host, ".bamboohr.com"):
		if rest := strings.TrimPrefix(path, "/careers/"); rest != path && rest != "" {
			return BambooHR, strings.TrimSuffix(host, ".bamboohr.com"), strings.Trim(rest, "/"), true
		}
		if rest := strings.TrimPrefix(path, "/jobs/view.php"); rest != path {
			if id := u.Query().Get("id"); id != "" {
				return BambooHR, strings.TrimSuffix(host, ".bamboohr.com"), id, true
			}
		}
	case strings.HasSuffix(host, ".teamtailor.com"):
		if id := teamtailorID(raw); id != "" {
			return Teamtailor, strings.TrimSuffix(host, ".teamtailor.com"), id, true
		}
	case strings.HasSuffix(host, ".pinpointhq.com"):
		if m := pinpointPostingPath.FindStringSubmatch(path); m != nil {
			return Pinpoint, strings.TrimSuffix(host, ".pinpointhq.com"), m[1], true
		}
	case strings.HasSuffix(host, ".icims.com"):
		if m := icimsJobPath.FindStringSubmatch(path); m != nil {
			return ICIMS, strings.TrimSuffix(host, ".icims.com"), m[1], true
		}
	}
	return "", "", "", false
}

// FetchJob finds one posting from a board's list, which is how every source here is read.
func (c *Client) FetchJob(ctx context.Context, board, id string) (connectors.Posting, error) {
	list, err := c.ListBoard(ctx, board)
	if err != nil {
		return connectors.Posting{}, err
	}
	for _, p := range list {
		if p.ExternalID == id {
			if NeedsEnrich(c.Source) {
				return c.Enrich(ctx, []connectors.Posting{p})[0], nil
			}
			return p, nil
		}
	}
	return connectors.Posting{}, ErrNotFound
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func htmlText(src string) string {
	if strings.TrimSpace(src) == "" {
		return ""
	}
	src = html.UnescapeString(src)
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
