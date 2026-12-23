package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
)

// The more ATS boards (Workable, SmartRecruiters, Recruitee, Personio, BambooHR) are searched like Lever and Ashby:
// board by board, for the boards the person watches, plus a few seeds when the source is picked by name. The
// aggregators (Remotive, Arbeitnow, Himalayas, USAJOBS, Adzuna) are searched only when picked by name, because each
// is a whole feed and a search should never ask for more than the person chose. USAJOBS and Adzuna need keys the
// person gets for themselves; they live in the OS keychain and in this server's memory, never in the database.

var moreBoardPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)

// validBoard says whether token can name a board on source. The older ATSs use lowercase names; the newer ones
// (SmartRecruiters in particular) are case-sensitive.
func validBoard(source, token string) bool {
	if ats.Is(source) {
		return moreBoardPattern.MatchString(token)
	}
	return boardPattern.MatchString(token)
}

func isNotFound(err error) bool {
	return errors.Is(err, ats.ErrNotFound) || errors.Is(err, lever.ErrorNotFound) || errors.Is(err, ashby.ErrorNotFound)
}

func isRateLimited(err error) bool {
	return errors.Is(err, ats.ErrRateLimited) || errors.Is(err, feeds.ErrRateLimited) || errors.Is(err, lever.ErrorRateLimited) || errors.Is(err, ashby.ErrorRateLimited)
}

// atsClient is the reader for one of the newer ATSs, made on first use.
func (s *Server) atsClient(source string) *ats.Client {
	s.sourcesMu.Lock()
	defer s.sourcesMu.Unlock()
	if s.atsClients == nil {
		s.atsClients = map[string]*ats.Client{}
	}
	c, ok := s.atsClients[source]
	if !ok {
		c = ats.NewClient(source)
		s.atsClients[source] = c
	}
	return c
}

// enricher reads descriptions for one page of results, for the sources whose list has none.
func (s *Server) enricher(source string) func(context.Context, []connectors.Posting) []connectors.Posting {
	if !ats.Is(source) || !ats.NeedsEnrich(source) {
		return nil
	}
	return s.atsClient(source).Enrich
}

func (s *Server) feedClient() *feeds.Client {
	s.sourcesMu.Lock()
	defer s.sourcesMu.Unlock()
	if s.feeds == nil {
		s.feeds = feeds.NewClient()
	}
	return s.feeds
}

func (s *Server) keys() feeds.Keys {
	s.sourcesMu.RLock()
	defer s.sourcesMu.RUnlock()
	return s.feedKeys
}

// searchFeed searches one aggregator and runs its postings through the same filters, fit and ratings as any board.
func (s *Server) searchFeed(ctx context.Context, q connectors.Query, source string) (connectors.SearchResult, error) {
	result := connectors.SearchResult{
		Postings: []connectors.Posting{}, Errors: []connectors.SearchError{}, Companies: []string{},
		KeywordsUsed: q.Keywords, WorkModeUsed: q.WorkMode, BoardsTotal: 1,
	}
	keys := s.keys()
	if !keys.Has(source) {
		return result, conflict("Add your free " + feeds.Label(source) + " key in Settings → Job sources first.")
	}
	progress := connectors.ProgressFrom(ctx)
	progress.SetTotal(1)
	req := feeds.Request{Keywords: q.Keywords, Location: strings.Join(q.SearchLocations(), ", "), Keys: keys}
	client := s.feedClient()
	var list []connectors.Posting
	var err error
	if q.CachedOnly {
		var found bool
		if list, found = client.Cached(source, req); !found {
			progress.BoardDone(0)
			return result, nil
		}
		result.BoardsCached = 1
	} else {
		fctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		list, err = client.Fetch(fctx, source, req)
		cancel()
	}
	if err != nil {
		progress.BoardDone(0)
		switch {
		case errors.Is(err, feeds.ErrBadKey), errors.Is(err, feeds.ErrNeedsKey):
			return result, conflict(err.Error())
		case isRateLimited(err):
			result.RateLimited = true
		}
		result.Errors = append(result.Errors, connectors.SearchError{Board: source, Message: err.Error(), Network: connectors.IsNetworkError(err)})
		return result, nil
	}
	result.BoardsSearched = 1
	result.PostingsScanned = len(list)
	oldest := time.Now().UTC().AddDate(0, 0, -q.PostedWithin)
	wantCompany := strings.ToLower(strings.TrimSpace(q.Company))
	var matched []connectors.Posting
	for _, p := range list {
		if wantCompany != "" && !strings.Contains(strings.ToLower(p.CompanyName), wantCompany) {
			continue
		}
		// Remote feeds are remote everywhere; USAJOBS and Adzuna were already narrowed by place on their side.
		if !customPostingMatches(p, q, oldest) {
			continue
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
		matched = append(matched, p)
	}
	progress.BoardDone(len(matched))
	finishCustom(ctx, &result, matched, q, nil)
	return result, nil
}

// ---------- the sources list, keys, and a check ----------

type sourceInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Kind      string `json:"kind"` // "ats" (a company's board) or "feed" (a list of jobs)
	NeedsKey  bool   `json:"needs_key"`
	HasKey    bool   `json:"has_key"`
	SignupURL string `json:"signup_url,omitempty"`
	Note      string `json:"note"`
	Boards    int    `json:"boards"` // seed boards searched when this source is picked
}

var feedNotes = map[string]struct{ note, signup string }{
	feeds.Remotive:  {"Remote jobs. Remotive shows each job a day late and asks that results link back to it, which they do.", ""},
	feeds.Arbeitnow: {"Jobs in Europe, many in Germany, and remote. Results link back to Arbeitnow.", ""},
	feeds.Himalayas: {"Remote jobs from around the world. Results link back to Himalayas.", ""},
	feeds.USAJobs:   {"U.S. federal government jobs. Free key: request one on USAJOBS, then paste it and your email here.", "https://developer.usajobs.gov/apirequest/"},
	feeds.Adzuna:    {"Jobs from many sites in 19 countries. Free key: register an app on Adzuna, then paste the app id and key here. Descriptions are short snippets.", "https://developer.adzuna.com/signup"},
}

var atsNotes = map[string]string{
	ats.Workable:        "Companies that hire through Workable. Add a company's name from its apply.workable.com address under Watched boards.",
	ats.SmartRecruiters: "Companies that hire through SmartRecruiters. A few are built in; add more under Watched boards.",
	ats.Recruitee:       "Companies that hire through Recruitee. Add the name from its company.recruitee.com address under Watched boards.",
	ats.Personio:        "Companies that hire through Personio. Add the name from its company.jobs.personio.de address under Watched boards.",
	ats.BambooHR:        "Companies that hire through BambooHR. Add the name from its company.bamboohr.com address under Watched boards.",
	ats.ICIMS:           "Companies that hire through iCIMS. Add the career-site address from its careers-site.icims.com page under Watched boards.",
	ats.Teamtailor:      "Companies that hire through Teamtailor. Add the name from its company.teamtailor.com address under Watched boards.",
	ats.Pinpoint:        "Companies that hire through Pinpoint. Add the name from its company.pinpointhq.com address under Watched boards.",
}

// sourcesStatus handles GET /v1/connectors/sources. It never returns a key, only whether one is set.
func (s *Server) sourcesStatus(w http.ResponseWriter, r *http.Request) error {
	keys := s.keys()
	out := []sourceInfo{}
	for _, id := range feeds.Sources {
		n := feedNotes[id]
		out = append(out, sourceInfo{ID: id, Label: feeds.Label(id), Kind: "feed", NeedsKey: feeds.NeedsKey(id), HasKey: keys.Has(id), SignupURL: n.signup, Note: n.note})
	}
	out = append(out, sourceInfo{ID: webDiscoverySource, Label: "DuckDuckGo web search", Kind: "web", HasKey: true,
		Note: "Optional public-web discovery. No key needed. Fistbump sends your search terms to DuckDuckGo and verifies matching links on supported employer boards."})
	for _, id := range ats.Sources {
		out = append(out, sourceInfo{ID: id, Label: ats.Label(id), Kind: "ats", HasKey: true, Note: atsNotes[id], Boards: len(ats.Seeds(id))})
	}
	writeJSON(w, http.StatusOK, struct {
		Sources       []sourceInfo `json:"sources"`
		AdzunaCountry string       `json:"adzuna_country"`
		USAJobsEmail  string       `json:"usajobs_email"`
	}{out, keys.AdzunaCountry, keys.USAJobsEmail})
	return nil
}

var countryPattern = regexp.MustCompile(`^[A-Za-z]{2}$`)

// setSourceKeys handles PUT /v1/connectors/sources/keys. The keys are held in memory; the app keeps them in the OS keychain
// and sends them again when the backend starts. A missing field leaves that key as it was; an empty string clears it.
func (s *Server) setSourceKeys(w http.ResponseWriter, r *http.Request) error {
	var body map[string]*string
	if err := decodeJSONLimit(w, r, &body, 8<<10); err != nil {
		return err
	}
	s.sourcesMu.Lock()
	k := s.feedKeys
	set := func(dst *string, name string) {
		if v, ok := body[name]; ok && v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&k.USAJobsKey, "usajobs_key")
	set(&k.USAJobsEmail, "usajobs_email")
	set(&k.AdzunaID, "adzuna_id")
	set(&k.AdzunaKey, "adzuna_key")
	set(&k.AdzunaCountry, "adzuna_country")
	if k.AdzunaCountry != "" && !countryPattern.MatchString(k.AdzunaCountry) {
		s.sourcesMu.Unlock()
		return validationFailed("The Adzuna country is two letters, such as us or gb")
	}
	for _, v := range []string{k.USAJobsKey, k.USAJobsEmail, k.AdzunaID, k.AdzunaKey} {
		if len(v) > 200 {
			s.sourcesMu.Unlock()
			return validationFailed("A key is too long")
		}
	}
	s.feedKeys = k
	s.sourcesMu.Unlock()
	if s.feeds != nil {
		_ = s.feeds.Clear() //answers kept under the old keys must not outlive them
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	return nil
}

// testSource handles POST /v1/connectors/sources/test: one real request to see that the source answers and its key works.
func (s *Server) testSource(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Source string `json:"source"`
	}
	if err := decodeJSONLimit(w, r, &body, 1<<10); err != nil {
		return err
	}
	if body.Source == webDiscoverySource {
		links, err := s.webSearchLinks(r.Context(), "software engineering careers jobs")
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "postings": len(links)})
		return nil
	}
	if !feeds.Is(body.Source) {
		return validationFailed("Choose one of the job sources to test")
	}
	keys := s.keys()
	if !keys.Has(body.Source) {
		return conflict("Add the key for " + feeds.Label(body.Source) + " first.")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	n, err := s.feedClient().Check(ctx, body.Source, keys)
	if err != nil {
		switch {
		case errors.Is(err, feeds.ErrBadKey):
			return conflict(feeds.Label(body.Source) + " refused the key. Check that it was copied whole, and for USAJOBS that the email is the one you registered with.")
		case isRateLimited(err):
			return upstreamError(feeds.Label(body.Source) + " is limiting requests right now. Try again in a minute.")
		}
		return upstreamError(feeds.Label(body.Source) + " did not answer. Try again.")
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "postings": n})
	return nil
}

// ---------- links ----------

// A pasted link from a site Fistbump does not read. Their postings are not fetched, but most name the employer's
// own page, which Fistbump can read, so the message says how to get that link.
var closedSites = map[string]string{
	"linkedin.com":      "LinkedIn",
	"indeed.com":        "Indeed",
	"joinhandshake.com": "Handshake",
	"glassdoor.com":     "Glassdoor",
	"ziprecruiter.com":  "ZipRecruiter",
}

func siteOf(host string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for domain, name := range closedSites {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return name
		}
	}
	return ""
}

// unwrapJobLink looks through the redirect links some sites put around an employer's page. It answers the link to
// use and, for a site whose own pages are not read, the explanation to show instead.
func unwrapJobLink(raw string) (link, blocked string) {
	link = strings.TrimSpace(raw)
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" {
		if u2, err2 := url.Parse("https://" + link); err2 == nil && u2.Hostname() != "" {
			u = u2
		} else {
			return link, ""
		}
	}
	name := siteOf(u.Hostname())
	if name == "" {
		return link, ""
	}
	// LinkedIn's "Apply" button goes through /safety/go with the employer's page in the url parameter.
	if inner := u.Query().Get("url"); inner != "" {
		if iu, err := url.Parse(inner); err == nil && iu.Scheme == "https" && iu.Hostname() != "" && siteOf(iu.Hostname()) == "" {
			return iu.String(), ""
		}
	}
	return link, name + " does not let other apps read its postings, so Fistbump does not open this link. Most postings there also appear on the employer's own page, which Fistbump can read: on " + name +
		", choose Apply or View on the company site, copy that address from the browser, and paste it here. Or copy the posting's text and use Paste instead."
}
