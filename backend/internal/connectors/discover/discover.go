// Package discover finds which applicant tracking system a company runs and which public board it uses,
// so the person can confirm it and add it to their watchlist. It reads at most one page, the careers page
// address the person pasted (its links and embed markers only, never its listings), or tries a company
// name as a board token against each ATS family's public board endpoint. Every candidate is confirmed by
// one list request that must return a non-empty board. A request spends at most MaxProbes requests.
package discover

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// MaxProbes is the most requests (the page fetch and every board list) one discovery may send.
const MaxProbes = 12

var (
	ErrBadInput    = errors.New("Enter a company name or a careers page address.")
	ErrBadURL      = errors.New("That is not a web address Fistbump can read. Use an http or https link.")
	ErrBlockedURL  = errors.New("That address points at this computer or a private network, so Fistbump will not open it.")
	ErrPage        = errors.New("The careers page could not be read")
	ErrNotFound    = errors.New("Board not found")
	ErrRateLimited = errors.New("The job board is limiting requests")
	ErrUnavailable = errors.New("The job board did not respond")
)

// Board is what one list request learned about a board.
type Board struct {
	Company string
	Jobs    int
	// Sample is up to three posting titles, so the person can tell whether it is the right company.
	Sample []string
}

// Verifier lists one public board with one request. It returns ErrNotFound for a board that does not exist,
// ErrRateLimited when the shared budget or the board says to wait, and ErrUnavailable for any other failure
// (including being offline).
type Verifier func(ctx context.Context, ats, token string) (Board, error)

// Known returns boards already known for a company name from the bundled company lists.
type Known func(company string) []Candidate

// Match is one confirmed board.
type Match struct {
	ATS        string   `json:"ats"`
	Token      string   `json:"token"`
	Company    string   `json:"company"`
	JobsFound  int      `json:"jobs_found"`
	Confidence string   `json:"confidence"` // "high", "medium" or "low"
	Evidence   []string `json:"evidence"`
	Sample     []string `json:"sample_titles"`
}

// Result is the outcome of one discovery.
type Result struct {
	Matches     []Match `json:"matches"`
	Ambiguous   bool    `json:"ambiguous"`
	Probes      int     `json:"probes"`
	Truncated   bool    `json:"truncated"`
	RateLimited bool    `json:"rate_limited"`
	// Unavailable is true when nothing was confirmed and every request failed for a reason other than "no such board".
	Unavailable bool   `json:"unavailable"`
	PageName    string `json:"page_name,omitempty"`
	Message     string `json:"message"`
}

// Request is what the person gave: a company name, a careers page address, or both.
type Request struct {
	Company string
	URL     string
}

// Prober runs discoveries.
type Prober struct {
	Verify Verifier
	Known  Known
	// HTTP fetches the careers page. Nil means SafeClient.
	HTTP *http.Client
	// Families is the order name probing tries ATS families in. Nil means DefaultFamilies.
	Families []string

	allowLocal bool // tests only: reach httptest servers on this machine
}

// DefaultFamilies are tried in this order when only a company name is given. iCIMS is left out: its board
// names (careers-acme) cannot be guessed from a company name.
var DefaultFamilies = []string{"greenhouse", "lever", "ashby", "workable", "smartrecruiters", "recruitee", "personio", "bamboohr"}

const concurrency = 4

type probe struct {
	Candidate
	level    int // 0: the whole name; 1: a variant
	known    bool
	pageLink bool
}

// Discover runs one discovery.
func (p *Prober) Discover(ctx context.Context, req Request) (Result, error) {
	company := strings.TrimSpace(req.Company)
	raw := strings.TrimSpace(req.URL)
	if (company == "" && raw == "") || len(company) > 120 {
		return Result{}, ErrBadInput
	}
	res := Result{Matches: []Match{}}
	var probes []probe
	spent := 0
	pageName := ""

	if raw != "" {
		u, err := parsePageURL(raw, p.allowLocal)
		if err != nil {
			return res, err
		}
		// The address itself may already be a board address: nothing to fetch then.
		for _, c := range Extract(u.String(), "the address you gave") {
			probes = append(probes, probe{Candidate: c, pageLink: true})
		}
		if len(probes) == 0 {
			hc := p.HTTP
			if hc == nil {
				hc = SafeClient()
			}
			body, err := fetchPage(ctx, hc, u)
			spent++
			if err != nil {
				res.Probes = spent
				return res, err
			}
			sig := readPage(body, u)
			pageName = sig.Name
			res.PageName = pageName
			for _, c := range sig.Candidates {
				probes = append(probes, probe{Candidate: c, pageLink: true})
			}
			if len(probes) == 0 {
				res.Probes = spent
				res.Message = "No known job board link was found on that page."
			}
		}
	} else {
		probes = p.nameProbes(company)
	}

	if len(probes) > MaxProbes-spent {
		probes = probes[:MaxProbes-spent]
		res.Truncated = true
	}
	hint := company
	if hint == "" {
		hint = pageName
	}
	matches, used, limited, failed, notFound := p.run(ctx, probes, hint, company != "" && raw != "")
	res.Probes = spent + used
	res.RateLimited = limited
	res.Matches = matches
	res.Ambiguous = ambiguous(matches)
	if len(matches) == 0 {
		res.Unavailable = !limited && failed > 0 && notFound == 0
		switch {
		case limited:
			res.Message = "A job board is limiting requests. Wait a minute and try again."
		case res.Unavailable:
			res.Message = "The job boards could not be reached. Check your connection and try again."
		case res.Message == "":
			res.Message = "No public board was found. The company may use a different system or a different board name."
		}
	} else if res.Ambiguous {
		res.Message = "More than one board looks like a match. Pick the right one."
	}
	return res, nil
}

// nameProbes builds the candidates for a bare company name: the bundled lists first, then the token variants
// against each family, whole name before variants.
func (p *Prober) nameProbes(company string) []probe {
	var out []probe
	seen := map[string]bool{}
	add := func(pr probe) {
		key := pr.ATS + "/" + strings.ToLower(pr.Token)
		if !seen[key] {
			seen[key] = true
			out = append(out, pr)
		}
	}
	if p.Known != nil {
		for _, c := range p.Known(company) {
			add(probe{Candidate: c, known: true})
		}
	}
	families := p.Families
	if families == nil {
		families = DefaultFamilies
	}
	variants := TokenVariants(company)
	type ranked struct {
		pr   probe
		rank int
	}
	var all []ranked
	for level, tok := range variants {
		for fi, fam := range families {
			// The whole name goes first on the likeliest families, then the variants, then the whole name on the rest.
			rank := 0
			switch {
			case level == 0 && fi < 4:
			case level > 0 && fi < 3:
				rank = 1
			case level == 0:
				rank = 2
			default:
				continue // variants are the likeliest guesses to hit another company, so they stay on the first families
			}
			all = append(all, ranked{probe{Candidate: Candidate{ATS: fam, Token: tok, Evidence: "tried the name “" + company + "” as a board name"}, level: min(level, 1)}, rank})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].rank < all[j].rank })
	for _, r := range all {
		add(r.pr)
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// run verifies probes, a few at a time, stopping as soon as a board says to wait.
func (p *Prober) run(ctx context.Context, probes []probe, hint string, hintGiven bool) (matches []Match, used int, limited bool, failed, notFound int) {
	type outcome struct {
		board Board
		err   error
		ran   bool
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]outcome, len(probes))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, pr := range probes {
		sem <- struct{}{}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func(i int, pr probe) {
			defer wg.Done()
			defer func() { <-sem }()
			b, err := p.Verify(ctx, pr.ATS, pr.Token)
			mu.Lock()
			results[i] = outcome{b, err, true}
			if errors.Is(err, ErrRateLimited) {
				limited = true
				cancel() // the budget says wait: send nothing more
			}
			mu.Unlock()
		}(i, pr)
	}
	wg.Wait()
	for i, r := range results {
		if !r.ran {
			continue
		}
		used++
		switch {
		case errors.Is(r.err, ErrNotFound):
			notFound++
			continue
		case r.err != nil:
			if !errors.Is(r.err, ErrRateLimited) {
				failed++
			}
			continue
		case r.board.Jobs <= 0:
			notFound++ // an empty board is not coverage
			continue
		}
		pr := probes[i]
		name := strings.TrimSpace(r.board.Company)
		if name == "" {
			name = pr.Token
		}
		conf, evidence := confidence(pr, name, hint, hintGiven)
		if conf == "" {
			notFound++
			continue
		}
		matches = append(matches, Match{ATS: pr.ATS, Token: pr.Token, Company: name, JobsFound: r.board.Jobs, Confidence: conf, Evidence: evidence, Sample: r.board.Sample})
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(matches, func(i, j int) bool {
		if rank[matches[i].Confidence] != rank[matches[j].Confidence] {
			return rank[matches[i].Confidence] < rank[matches[j].Confidence]
		}
		return matches[i].JobsFound > matches[j].JobsFound
	})
	return matches, used, limited, failed, notFound
}

// confidence rates a confirmed board and says why, or returns "" when the board's company name does not
// plausibly match the name asked for.
func confidence(pr probe, boardCompany, hint string, hintGiven bool) (string, []string) {
	evidence := []string{pr.Evidence}
	match := Plausible(hint, boardCompany, pr.Token)
	switch {
	case pr.pageLink:
		if hintGiven && !match {
			return "low", append(evidence, "the board's name “"+boardCompany+"” does not look like “"+hint+"”")
		}
		return "high", append(evidence, "the board is open and lists postings")
	case !match:
		return "", nil
	case pr.known:
		return "high", []string{"listed in Fistbump's bundled company boards", "the board is open and lists postings"}
	case pr.level == 0 && Normalize(pr.Token) == Normalize(hint):
		return "medium", append(evidence, "the board is open and lists postings")
	default:
		return "low", append(evidence, "a shortened form of the name, so check it is the right company")
	}
}

// ambiguous is true when two or more boards are both likely: nothing is preselected then.
func ambiguous(ms []Match) bool {
	n := 0
	for _, m := range ms {
		if m.Confidence != "low" {
			n++
		}
	}
	return n > 1
}

// Normalize lowercases a name and keeps only letters and digits.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Plausible says whether a board's company name (or token) fits the name asked for: equal once spaces,
// case and punctuation are dropped, or one holds the other (at least four characters). An empty hint
// matches anything.
func Plausible(want, boardCompany, token string) bool {
	w := Normalize(want)
	if w == "" {
		return true
	}
	names := []string{Normalize(boardCompany)}
	if names[0] == "" {
		names = []string{Normalize(token)} // a board that reports no name is judged by its token
	}
	for _, have := range names {
		if have == "" {
			continue
		}
		if have == w {
			return true
		}
		short, long := have, w
		if len(short) > len(long) {
			short, long = long, short
		}
		if len(short) >= 4 && strings.Contains(long, short) {
			return true
		}
	}
	return false
}

var companySuffixes = map[string]bool{
	"inc": true, "incorporated": true, "corp": true, "corporation": true, "llc": true, "ltd": true, "limited": true,
	"co": true, "company": true, "gmbh": true, "ag": true, "plc": true, "sa": true, "bv": true, "the": true,
}

// TokenVariants turns a company name into the board names worth trying, most likely first: the words joined
// ("acmecorp"), then joined with hyphens, then without a legal suffix ("acme"), then the first word alone.
func TokenVariants(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	if len(words) == 0 {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if len(s) >= 2 && len(s) <= 63 && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(strings.Join(words, ""))
	if len(words) > 1 {
		add(strings.Join(words, "-"))
	}
	core := words
	for len(core) > 1 && companySuffixes[core[len(core)-1]] {
		core = core[:len(core)-1]
	}
	if len(core) > 0 && core[0] == "the" && len(core) > 1 {
		core = core[1:]
	}
	add(strings.Join(core, ""))
	if len(core) > 1 {
		add(strings.Join(core, "-"))
		add(core[0])
	}
	return out
}
