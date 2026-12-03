package ats

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// serve answers every request from routes (keyed by host+path) and counts them.
func serve(t *testing.T, source string, routes map[string]string) (*Client, *int) {
	t.Helper()
	hits := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		body, ok := routes[r.Host+r.URL.Path]
		if !ok {
			body, ok = routes[r.Host+r.URL.Path+"?"+r.URL.RawQuery]
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	client := srv.Client()
	base := client.Transport.(*http.Transport).Clone()
	base.DialContext = nil
	base.DialTLSContext = nil
	client.Transport = rewrite{base: srv.Client().Transport, to: target.Host}
	c := NewClient(source)
	c.HTTP = client
	return c, &hits
}

// rewrite sends each request to the test server and keeps the original host in Host, so routes can tell sites apart.
type rewrite struct {
	base http.RoundTripper
	to   string
}

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Host = req.URL.Host
	clone.URL.Host = r.to
	return r.base.RoundTrip(clone)
}

func TestWorkable(t *testing.T) {
	c, _ := serve(t, Workable, map[string]string{"apply.workable.com/api/v1/widget/accounts/acme": `{"name":"Acme Inc","jobs":[
		{"title":"Data Engineer","shortcode":"ABC123","department":"Data","url":"https://apply.workable.com/acme/j/ABC123/","city":"Austin","state":"TX","country":"United States","telecommuting":false,"published_on":"2026-11-01","description":"<p>Build pipelines.</p><ul><li>SQL</li><li>Python</li></ul>"},
		{"title":"Support Lead","shortcode":"XYZ789","telecommuting":true,"country":"Canada","published_on":"2026-10-01"}]}`})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	p := list[0]
	if p.Source != Workable || p.CompanyName != "Acme Inc" || p.Location != "Austin, TX, United States" || p.ExternalID != "ABC123" {
		t.Fatalf("posting: %+v", p)
	}
	if !strings.Contains(p.RawText, "- SQL") || p.UpdatedAt.IsZero() {
		t.Fatalf("text or date: %q %v", p.RawText, p.UpdatedAt)
	}
	if list[1].WorkMode != "Remote" {
		t.Fatalf("work mode %q", list[1].WorkMode)
	}
}

func TestSmartRecruitersEnrich(t *testing.T) {
	c, hits := serve(t, SmartRecruiters, map[string]string{
		"api.smartrecruiters.com/v1/companies/Acme/postings":           `{"totalFound":1,"content":[{"id":"111222333","name":"Analyst","releasedDate":"2026-11-02T10:00:00.000Z","company":{"name":"Acme"},"location":{"fullLocation":"Berlin, Germany","remote":false,"hybrid":true},"department":{"label":"Finance"}}]}`,
		"api.smartrecruiters.com/v1/companies/Acme/postings/111222333": `{"jobAd":{"sections":{"jobDescription":{"title":"Job Description","text":"<p>Analyze <b>spend</b>.</p>"},"qualifications":{"title":"Qualifications","text":"<ul><li>Excel</li></ul>"}}}}`,
	})
	list, err := c.ListBoard(context.Background(), "Acme")
	if err != nil || len(list) != 1 || list[0].WorkMode != "Hybrid" {
		t.Fatalf("list: %v %+v", err, list)
	}
	if *hits != 1 {
		t.Fatalf("a list costs one request, got %d", *hits)
	}
	got := c.Enrich(context.Background(), list)
	if !strings.Contains(got[0].RawText, "Analyze spend.") || !strings.Contains(got[0].RawText, "- Excel") {
		t.Fatalf("description: %q", got[0].RawText)
	}
	c.Enrich(context.Background(), list) //a second page of the same posting is not asked for again
	if *hits != 2 {
		t.Fatalf("details are kept: %d requests", *hits)
	}
	if _, _, found := c.CachedBoard("Acme"); !found {
		t.Fatal("the list is kept")
	}
	if _, err := c.ListBoard(context.Background(), "Acme"); err != nil || *hits != 2 {
		t.Fatalf("the list came from memory: %v %d", err, *hits)
	}
}

func TestRecruitee(t *testing.T) {
	c, _ := serve(t, Recruitee, map[string]string{"acme.recruitee.com/api/offers": `{"offers":[{"slug":"ops-manager","title":"Ops Manager","description":"<p>Run ops</p>","requirements":"<ul><li>Leadership</li></ul>","location":"Paris, France","remote":false,"hybrid":true,"careers_url":"https://careers.acme.com/o/ops-manager","published_at":"2026-11-27 15:40:24 UTC","company_name":"Acme","salary":{"min":90000,"max":110000,"period":"year","currency":"USD"}}]}`})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v", err)
	}
	p := list[0]
	if p.ListingURL != "https://careers.acme.com/o/ops-manager" || p.WorkMode != "Hybrid" || p.PayMin != 90000 || p.PayMax != 110000 || p.UpdatedAt.IsZero() {
		t.Fatalf("posting: %+v", p)
	}
	if !strings.Contains(p.RawText, "- Leadership") {
		t.Fatalf("text %q", p.RawText)
	}
}

func TestPersonio(t *testing.T) {
	c, _ := serve(t, Personio, map[string]string{"acme.jobs.personio.de/xml": `<?xml version="1.0"?><workzag-jobs>
	  <position><id>42</id><office>Munich</office><department>Eng</department><name>Backend Developer</name><createdAt>2026-11-10T08:00:00+00:00</createdAt>
	    <jobDescriptions><jobDescription><name>Tasks</name><value>&lt;ul&gt;&lt;li&gt;Write Go&lt;/li&gt;&lt;/ul&gt;</value></jobDescription></jobDescriptions></position></workzag-jobs>`})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v", err)
	}
	if list[0].ListingURL != "https://acme.jobs.personio.de/job/42" || list[0].Location != "Munich" || !strings.Contains(list[0].RawText, "- Write Go") {
		t.Fatalf("posting: %+v", list[0])
	}
}

func TestBambooHR(t *testing.T) {
	c, _ := serve(t, BambooHR, map[string]string{
		"acme.bamboohr.com/careers/list":     `{"result":[{"id":"7","jobOpeningName":"Accountant","departmentLabel":"Finance","employmentStatusLabel":"Full-Time","isRemote":true,"location":{"city":"Boise","state":"Idaho"}}]}`,
		"acme.bamboohr.com/careers/7/detail": `{"result":{"jobOpening":{"description":"<p>Close the books.</p>"}}}`,
	})
	list, err := c.ListBoard(context.Background(), "acme")
	if err != nil || len(list) != 1 || list[0].WorkMode != "Remote" || list[0].Location != "Boise, Idaho" {
		t.Fatalf("list: %v %+v", err, list)
	}
	got := c.Enrich(context.Background(), list)
	if !strings.Contains(got[0].RawText, "Close the books.") {
		t.Fatalf("description %q", got[0].RawText)
	}
}

func TestUnknownBoardAndBadToken(t *testing.T) {
	c, _ := serve(t, Recruitee, map[string]string{})
	if _, err := c.ListBoard(context.Background(), "nobody"); err != ErrNotFound {
		t.Fatalf("want not found, got %v", err)
	}
	if _, err := c.ListBoard(context.Background(), "evil.com/x"); err != ErrBadToken {
		t.Fatalf("want bad token, got %v", err)
	}
}

func TestParseLink(t *testing.T) {
	cases := map[string][3]string{
		"https://jobs.smartrecruiters.com/BoschGroup/744000012345-software-engineer": {SmartRecruiters, "BoschGroup", "744000012345"},
		"apply.workable.com/acme/j/ABC123/":                                          {Workable, "acme", "ABC123"},
		"https://acme.recruitee.com/o/ops-manager":                                   {Recruitee, "acme", "ops-manager"},
		"https://acme.jobs.personio.de/job/42?language=en":                           {Personio, "acme", "42"},
		"https://acme.bamboohr.com/careers/7":                                        {BambooHR, "acme", "7"},
		"https://acme.bamboohr.com/jobs/view.php?id=7":                               {BambooHR, "acme", "7"},
	}
	for raw, want := range cases {
		s, b, id, ok := ParseLink(raw)
		if !ok || s != want[0] || b != want[1] || id != want[2] {
			t.Errorf("%s: got %s %s %s %v", raw, s, b, id, ok)
		}
	}
	if _, _, _, ok := ParseLink("https://example.com/jobs/1"); ok {
		t.Error("an unrelated link is not one of these")
	}
}
