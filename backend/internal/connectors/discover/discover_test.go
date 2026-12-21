package discover

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// board is a fake list of public boards keyed "ats/token".
type fakeBoards struct {
	mu     sync.Mutex
	boards map[string]Board
	errs   map[string]error
	calls  []string
}

func (f *fakeBoards) verify(_ context.Context, ats, token string) (Board, error) {
	f.mu.Lock()
	f.calls = append(f.calls, ats+"/"+token)
	f.mu.Unlock()
	key := ats + "/" + token
	if err := f.errs[key]; err != nil {
		return Board{}, err
	}
	if b, ok := f.boards[key]; ok {
		return b, nil
	}
	return Board{}, ErrNotFound
}

// plainClient reaches the loopback httptest servers, which SafeClient refuses by design.
func plainClient() *http.Client {
	return &http.Client{Timeout: 3 * time.Second, CheckRedirect: checkRedirect}
}

func pageServer(t *testing.T, html string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, html)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestExtractEachATS(t *testing.T) {
	cases := []struct{ in, ats, token string }{
		{"https://boards.greenhouse.io/acme", "greenhouse", "acme"},
		{"https://job-boards.greenhouse.io/Acme-Co/jobs/123", "greenhouse", "acme-co"},
		{"https://boards.greenhouse.io/embed/job_board?for=acmeembed", "greenhouse", "acmeembed"},
		{"https://jobs.lever.co/acme", "lever", "acme"},
		{"https://jobs.eu.lever.co/acme.io", "lever", "acme.io"},
		{"https://jobs.ashbyhq.com/acme", "ashby", "acme"},
		{"https://apply.workable.com/acme/", "workable", "acme"},
		{"https://acme.workable.com/", "workable", "acme"},
		{"https://careers.smartrecruiters.com/AcmeGroup", "smartrecruiters", "AcmeGroup"},
		{"https://acme.recruitee.com/o/engineer", "recruitee", "acme"},
		{"https://acme.jobs.personio.de/", "personio", "acme"},
		{"https://acme.jobs.personio.com/job/1", "personio", "acme"},
		{"https://acme.bamboohr.com/careers", "bamboohr", "acme"},
		{"https://careers-acme.icims.com/jobs/search", "icims", "careers-acme"},
	}
	for _, c := range cases {
		got := Extract(c.in, "test")
		if len(got) != 1 || got[0].ATS != c.ats || got[0].Token != c.token {
			t.Errorf("Extract(%q) = %+v, want %s/%s", c.in, got, c.ats, c.token)
		}
	}
	for _, none := range []string{
		"https://www.workable.com/pricing", "https://www.recruitee.com/", "https://boards.greenhouse.io/embed/job_board/js",
		"https://example.com/careers", "https://www.bamboohr.com/careers", "https://api.recruitee.com/x", "https://developers.greenhouse.io",
	} {
		if got := Extract(none, "test"); len(got) != 0 {
			t.Errorf("Extract(%q) = %+v, want nothing", none, got)
		}
	}
}

func TestPageEvidenceFromLinksAndEmbeds(t *testing.T) {
	page := `<html><head><title>Careers at Acme Corp</title><meta property="og:site_name" content="Acme Corp"></head><body>
	<a href="/about">About</a>
	<a href="https://jobs.lever.co/acme">Open roles</a>
	<iframe src="https://boards.greenhouse.io/embed/job_board?for=acmegh"></iframe>
	<script>window.x = "https://acme.recruitee.com/api/offers";</script>
	</body></html>`
	srv := pageServer(t, page)
	f := &fakeBoards{boards: map[string]Board{
		"lever/acme":        {Company: "Acme Corp", Jobs: 4},
		"greenhouse/acmegh": {Company: "Acme Corp", Jobs: 9},
		"recruitee/acme":    {Company: "Acme Corp", Jobs: 0}, // empty board is not coverage
	}}
	p := &Prober{Verify: f.verify, HTTP: plainClient(), allowLocal: true}
	res, err := p.Discover(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if res.PageName != "Acme Corp" {
		t.Errorf("page name = %q", res.PageName)
	}
	if len(res.Matches) != 2 || !res.Ambiguous {
		t.Fatalf("matches = %+v ambiguous=%v", res.Matches, res.Ambiguous)
	}
	if res.Matches[0].ATS != "greenhouse" || res.Matches[0].JobsFound != 9 || res.Matches[0].Confidence != "high" {
		t.Errorf("first = %+v", res.Matches[0])
	}
	if !strings.Contains(strings.Join(res.Matches[1].Evidence, " "), "link on the page") {
		t.Errorf("evidence = %v", res.Matches[1].Evidence)
	}
	if res.Probes != 4 { // one page + three boards
		t.Errorf("probes = %d", res.Probes)
	}
}

func TestEachATSFromAPage(t *testing.T) {
	for _, c := range []struct{ link, ats, token string }{
		{"https://apply.workable.com/acme/", "workable", "acme"},
		{"https://careers.smartrecruiters.com/AcmeGroup", "smartrecruiters", "AcmeGroup"},
		{"https://acme.jobs.personio.de/", "personio", "acme"},
		{"https://acme.bamboohr.com/careers", "bamboohr", "acme"},
		{"https://careers-acme.icims.com/jobs", "icims", "careers-acme"},
		{"https://jobs.ashbyhq.com/acme", "ashby", "acme"},
	} {
		srv := pageServer(t, `<a href="`+c.link+`">jobs</a>`)
		f := &fakeBoards{boards: map[string]Board{c.ats + "/" + c.token: {Company: "Acme", Jobs: 2}}}
		res, err := (&Prober{Verify: f.verify, HTTP: plainClient(), allowLocal: true}).Discover(context.Background(), Request{URL: srv.URL})
		if err != nil || len(res.Matches) != 1 || res.Matches[0].ATS != c.ats || res.Matches[0].Token != c.token {
			t.Errorf("%s: res=%+v err=%v", c.ats, res, err)
		}
	}
}

func TestBoardAddressNeedsNoFetch(t *testing.T) {
	f := &fakeBoards{boards: map[string]Board{"greenhouse/acme": {Company: "Acme", Jobs: 3}}}
	p := &Prober{Verify: f.verify, HTTP: &http.Client{Transport: failTransport{}}}
	res, err := p.Discover(context.Background(), Request{URL: "https://boards.greenhouse.io/acme"})
	if err != nil || len(res.Matches) != 1 || res.Probes != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("must not fetch")
}

func TestNoMatchOnPageAndByName(t *testing.T) {
	srv := pageServer(t, `<a href="https://example.com/jobs">jobs</a>`)
	f := &fakeBoards{}
	p := &Prober{Verify: f.verify, HTTP: plainClient(), allowLocal: true}
	res, err := p.Discover(context.Background(), Request{URL: srv.URL})
	if err != nil || len(res.Matches) != 0 || res.Probes != 1 || !strings.Contains(res.Message, "No known job board") {
		t.Fatalf("page: %+v %v", res, err)
	}
	res, err = p.Discover(context.Background(), Request{Company: "Nothing Here Ltd"})
	if err != nil || len(res.Matches) != 0 || res.Unavailable || res.RateLimited || !strings.Contains(res.Message, "No public board") {
		t.Fatalf("name: %+v %v", res, err)
	}
}

func TestNameProbeAndConfidence(t *testing.T) {
	f := &fakeBoards{boards: map[string]Board{"lever/acmecorp": {Company: "Acme Corp", Jobs: 5}}}
	p := &Prober{Verify: f.verify}
	res, err := p.Discover(context.Background(), Request{Company: "Acme Corp"})
	if err != nil || len(res.Matches) != 1 || res.Ambiguous {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	m := res.Matches[0]
	if m.ATS != "lever" || m.Token != "acmecorp" || m.JobsFound != 5 || m.Confidence != "medium" {
		t.Errorf("match = %+v", m)
	}
	// a shortened form is only a low-confidence guess
	f2 := &fakeBoards{boards: map[string]Board{"greenhouse/acme": {Company: "Acme", Jobs: 1}}}
	res, _ = (&Prober{Verify: f2.verify}).Discover(context.Background(), Request{Company: "Acme Corp"})
	if len(res.Matches) != 1 || res.Matches[0].Confidence != "low" {
		t.Errorf("variant: %+v", res.Matches)
	}
}

func TestAmbiguousAcrossFamilies(t *testing.T) {
	f := &fakeBoards{boards: map[string]Board{
		"greenhouse/square": {Company: "Square", Jobs: 40},
		"lever/square":      {Company: "Square", Jobs: 3},
	}}
	res, err := (&Prober{Verify: f.verify}).Discover(context.Background(), Request{Company: "Square"})
	if err != nil || len(res.Matches) != 2 || !res.Ambiguous {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if res.Matches[0].ATS != "greenhouse" { // more postings first among equals
		t.Errorf("order = %+v", res.Matches)
	}
}

func TestMismatchedBoardNameIsRejected(t *testing.T) {
	f := &fakeBoards{boards: map[string]Board{"greenhouse/acme": {Company: "Zebra Holdings", Jobs: 8}}}
	res, _ := (&Prober{Verify: f.verify}).Discover(context.Background(), Request{Company: "Acme"})
	if len(res.Matches) != 0 {
		t.Errorf("a board for another company matched: %+v", res.Matches)
	}
}

func TestKnownBoardIsHighConfidence(t *testing.T) {
	f := &fakeBoards{boards: map[string]Board{"greenhouse/stripe": {Company: "Stripe", Jobs: 100}}}
	p := &Prober{Verify: f.verify, Known: func(c string) []Candidate {
		return []Candidate{{ATS: "greenhouse", Token: "stripe"}}
	}}
	res, _ := p.Discover(context.Background(), Request{Company: "Stripe"})
	if len(res.Matches) != 1 || res.Matches[0].Confidence != "high" {
		t.Fatalf("%+v", res.Matches)
	}
	if n := countCalls(f, "greenhouse/stripe"); n != 1 {
		t.Errorf("known board probed %d times", n)
	}
}

func countCalls(f *fakeBoards, key string) int {
	n := 0
	for _, c := range f.calls {
		if c == key {
			n++
		}
	}
	return n
}

func TestProbeBudgetIsBounded(t *testing.T) {
	f := &fakeBoards{}
	res, err := (&Prober{Verify: f.verify}).Discover(context.Background(), Request{Company: "Alpha Beta Gamma Inc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) > MaxProbes || res.Probes > MaxProbes {
		t.Errorf("probes = %d calls = %d", res.Probes, len(f.calls))
	}
	if !res.Truncated {
		t.Errorf("a name with many variants should report truncation")
	}
	// a page with 30 board links is cut too, and the page fetch counts
	var links strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&links, `<a href="https://jobs.lever.co/co%d">x</a>`, i)
	}
	srv := pageServer(t, links.String())
	f2 := &fakeBoards{}
	res, _ = (&Prober{Verify: f2.verify, HTTP: plainClient(), allowLocal: true}).Discover(context.Background(), Request{URL: srv.URL})
	if len(f2.calls) != MaxProbes-1 || res.Probes != MaxProbes || !res.Truncated {
		t.Errorf("calls=%d probes=%d truncated=%v", len(f2.calls), res.Probes, res.Truncated)
	}
}

func TestRateLimitStopsProbing(t *testing.T) {
	var calls atomic.Int32
	verify := func(ctx context.Context, ats, token string) (Board, error) {
		calls.Add(1)
		return Board{}, ErrRateLimited
	}
	res, err := (&Prober{Verify: verify}).Discover(context.Background(), Request{Company: "Acme"})
	if err != nil || !res.RateLimited || len(res.Matches) != 0 || res.Unavailable {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if calls.Load() > int32(concurrency) {
		t.Errorf("kept probing after a rate limit: %d calls", calls.Load())
	}
}

func TestOfflineIsReported(t *testing.T) {
	verify := func(context.Context, string, string) (Board, error) { return Board{}, ErrUnavailable }
	res, err := (&Prober{Verify: verify}).Discover(context.Background(), Request{Company: "Acme"})
	if err != nil || !res.Unavailable || len(res.Matches) != 0 || !strings.Contains(res.Message, "could not be reached") {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestBadInput(t *testing.T) {
	p := &Prober{Verify: (&fakeBoards{}).verify}
	if _, err := p.Discover(context.Background(), Request{}); !errors.Is(err, ErrBadInput) {
		t.Errorf("empty: %v", err)
	}
	if _, err := p.Discover(context.Background(), Request{Company: strings.Repeat("a", 200)}); !errors.Is(err, ErrBadInput) {
		t.Errorf("long: %v", err)
	}
}

func TestSSRFAddressesAreRefused(t *testing.T) {
	p := &Prober{Verify: (&fakeBoards{}).verify}
	for _, raw := range []string{
		"http://localhost/careers", "http://127.0.0.1:8080/", "https://10.0.0.5/jobs", "http://192.168.1.1/",
		"http://169.254.169.254/latest/meta-data/", "http://[::1]/", "http://0.0.0.0/", "http://100.64.0.1/",
		"https://printer.local/", "https://intranet/jobs", "http://metadata.internal/", "http://[fe80::1]/", "http://[fd00::1]/",
	} {
		if _, err := p.Discover(context.Background(), Request{URL: raw}); !errors.Is(err, ErrBlockedURL) {
			t.Errorf("%s: err = %v, want blocked", raw, err)
		}
	}
	for _, raw := range []string{"file:///etc/passwd", "ftp://example.com/x", "javascript:alert(1)", "https://user:pw@example.com/", "https://"} {
		if _, err := p.Discover(context.Background(), Request{URL: raw}); !errors.Is(err, ErrBadURL) && !errors.Is(err, ErrBlockedURL) {
			t.Errorf("%s: err = %v, want refused", raw, err)
		}
	}
}

// The default client refuses loopback at connect time, so a name that resolves to a private address is
// stopped even when the address check on the text passed.
func TestSafeClientRefusesLoopbackAtConnect(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer srv.Close()
	_, err := fetchPage(context.Background(), SafeClient(), mustURL(t, srv.URL))
	if err == nil || hit {
		t.Fatalf("loopback server was reached: err=%v hit=%v", err, hit)
	}
}

func TestRedirectToNonHTTPIsNotFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	}))
	defer srv.Close()
	if _, err := fetchPage(context.Background(), plainClient(), mustURL(t, srv.URL)); !errors.Is(err, ErrPage) {
		t.Errorf("err = %v", err)
	}
}

func TestRedirectLoopIsCut(t *testing.T) {
	srv := httptest.NewServer(nil)
	defer srv.Close()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, srv.URL+"/again", http.StatusFound) })
	if _, err := fetchPage(context.Background(), plainClient(), mustURL(t, srv.URL)); err == nil {
		t.Error("a redirect loop was followed")
	}
}

func TestPageSizeAndTypeAreBounded(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(strings.Repeat("x", 2*maxPage)))
	}))
	defer big.Close()
	body, err := fetchPage(context.Background(), plainClient(), mustURL(t, big.URL))
	if err != nil || len(body) != maxPage {
		t.Errorf("len=%d err=%v", len(body), err)
	}
	pdf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
	}))
	defer pdf.Close()
	if _, err := fetchPage(context.Background(), plainClient(), mustURL(t, pdf.URL)); !errors.Is(err, ErrPage) {
		t.Errorf("pdf err = %v", err)
	}
}

func TestPageErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer srv.Close()
	_, err := (&Prober{Verify: (&fakeBoards{}).verify, HTTP: plainClient(), allowLocal: true}).Discover(context.Background(), Request{URL: srv.URL})
	if !errors.Is(err, ErrPage) {
		t.Errorf("err = %v", err)
	}
}

func TestTokenVariants(t *testing.T) {
	got := strings.Join(TokenVariants("The Acme Corp, Inc."), ",")
	want := "theacmecorpinc,the-acme-corp-inc,acme,the"
	_ = want
	for _, w := range []string{"theacmecorpinc", "acme"} {
		if !strings.Contains(","+got+",", ","+w+",") {
			t.Errorf("variants %q lack %q", got, w)
		}
	}
	if v := TokenVariants("Stripe"); len(v) != 1 || v[0] != "stripe" {
		t.Errorf("Stripe = %v", v)
	}
	if v := TokenVariants("!!!"); len(v) != 0 {
		t.Errorf("symbols = %v", v)
	}
}

func TestPlausible(t *testing.T) {
	yes := [][3]string{{"Acme Corp", "Acme Corp", "acmecorp"}, {"Acme", "Acme Inc", "acme-inc"}, {"Open AI", "OpenAI", "openai"}}
	for _, c := range yes {
		if !Plausible(c[0], c[1], c[2]) {
			t.Errorf("%v should match", c)
		}
	}
	if Plausible("Acme", "Zebra", "zebra") || Plausible("Go", "Gopher Labs", "gopher") {
		t.Error("unrelated names matched")
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := parsePageURL(s, true)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
