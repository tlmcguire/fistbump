package ats

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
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

func TestICIMS(t *testing.T) {
	// The list is server-rendered HTML: cards with facility, title, a description snippet and
	// location fields, paginated through rel="next". The detail page carries a schema.org block.
	c, hits := serve(t, ICIMS, map[string]string{
		"careers-acme.icims.com/jobs/search?ss=1&in_iframe=1": `<html><head>
<link rel="next" href="https://careers-acme.icims.com/jobs/search?pr=1&amp;in_iframe=1&amp;searchRelation=keyword_all" /></head>
<body><ul class="container-fluid iCIMS_JobsTable">
<li class="iCIMS_JobCardItem"><div class="row">
<div class="col-xs-6 header left"><span class="sr-only field-label">Facility</span><span >Acme Headquarters</span></div>
<div class="col-xs-12 title"><a href="https://careers-acme.icims.com/jobs/123/data-engineer/job?in_iframe=1" class="iCIMS_Anchor" title="123 - Data Engineer"><span class="sr-only field-label">Title</span><h3 >Data Engineer</h3></a></div>
<div class="col-xs-12 description">Build pipelines with &lt;b&gt;Python&lt;/b&gt;.</div>
<div class="col-xs-12 additionalFields"><dl class="iCIMS_JobHeaderGroup">
<div class="iCIMS_JobHeaderTag"><dt class="iCIMS_JobHeaderField">ID</dt><dd class="iCIMS_JobHeaderData"><span >123</span></dd></div>
<div class="iCIMS_JobHeaderTag"><dt class="iCIMS_JobHeaderField"><span class="sr-only field-label">Job Location</span></dt><dd class="iCIMS_JobHeaderData"><span >US-TX-Austin</span></dd></div>
<div class="iCIMS_JobHeaderTag"><dt class="iCIMS_JobHeaderField">Position Type</dt><dd class="iCIMS_JobHeaderData"><span >Full Time</span></dd></div>
</dl></div></div></li>
<li class="iCIMS_JobCardItem"><div class="row">
<div class="col-xs-12 title"><a href="https://careers-acme.icims.com/jobs/124/support-analyst/job?in_iframe=1" class="iCIMS_Anchor" title="124 - Support Analyst"><span class="sr-only field-label">Title</span><h3 >Support Analyst</h3></a></div>
<div class="col-xs-12 additionalFields"><dl class="iCIMS_JobHeaderGroup">
<div class="iCIMS_JobHeaderTag"><dt class="iCIMS_JobHeaderField"><span class="sr-only field-label">Job Location</span></dt><dd class="iCIMS_JobHeaderData"><span >Remote - US</span></dd></div>
</dl></div></div></li>
</ul></body></html>`,
		"careers-acme.icims.com/jobs/search?pr=1&in_iframe=1&searchRelation=keyword_all": `<html><body>
<li class="iCIMS_JobCardItem"><div class="row">
<div class="col-xs-6 header right"><span class="sr-only field-label">Job Locations</span><span >US-NE-Omaha</span></div>
<div class="col-xs-12 title"><a href="https://careers-acme.icims.com/jobs/125/ops-manager/job?in_iframe=1" class="iCIMS_Anchor" title="125 - Ops Manager"><span class="sr-only field-label">Job Title</span><h3 >Ops Manager</h3></a></div>
<div class="col-xs-12 additionalFields"><dl class="iCIMS_JobHeaderGroup">
<div class="iCIMS_JobHeaderTag"><dt class="iCIMS_JobHeaderField">Posted Date</dt><dd class="iCIMS_JobHeaderData"><span >5 days ago</span></dd></div>
</dl></div>
</div></li>
</body></html>`,
		"careers-acme.icims.com/jobs/123/job": `<html><head>
<script type="application/ld+json">{"@type":"JobPosting","title":"Data Engineer","datePosted":"2026-12-01T09:00:00.000Z","description":"<h2>Role</h2><p>Build <b>pipelines</b>.</p>"}</script>
</head><body>the full posting</body></html>`,
	})
	list, err := c.ListBoard(context.Background(), "careers-acme")
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	if *hits != 2 {
		t.Fatalf("two pages were read, got %d requests", *hits)
	}
	p := list[0]
	if p.Source != ICIMS || p.ExternalID != "123" || p.PositionTitle != "Data Engineer" || p.Location != "Austin, TX" {
		t.Fatalf("posting: %+v", p)
	}
	if p.ListingURL != "https://careers-acme.icims.com/jobs/123/data-engineer/job?in_iframe=1" {
		t.Fatalf("listing url %q does not stand as the site gives it", p.ListingURL)
	}
	if !strings.Contains(p.RawText, "Acme Headquarters") || !strings.Contains(p.RawText, "Build pipelines with Python.") {
		t.Fatalf("raw text %q", p.RawText)
	}
	if list[1].WorkMode != "Remote" {
		t.Fatalf("work mode %q", list[1].WorkMode)
	}
	if list[2].PositionTitle != "Ops Manager" || list[2].ExternalID != "125" || list[2].Location != "Omaha, NE" {
		t.Fatalf("the second page was not read: %+v", list[2])
	}
	if list[2].UpdatedAt.IsZero() || time.Since(list[2].UpdatedAt) < 4*24*time.Hour || time.Since(list[2].UpdatedAt) > 6*24*time.Hour {
		t.Fatalf("the posted date was not read: %v", list[2].UpdatedAt)
	}
	got := c.Enrich(context.Background(), list[:1])
	if !strings.Contains(got[0].RawText, "Build pipelines.") || got[0].UpdatedAt.IsZero() || got[0].UpdatedAt.Year() != 2026 {
		t.Fatalf("enrich: %q %v", got[0].RawText, got[0].UpdatedAt)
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
		"https://careers-acme.icims.com/jobs/123/data-engineer/job?in_iframe=1":      {ICIMS, "careers-acme", "123"},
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

func TestICIMSStaysOnItsCareerSite(t *testing.T) {
	if got := icimsSameSite("https://careers-acme.icims.com/jobs/search", "/jobs/search?pr=1"); got != "https://careers-acme.icims.com/jobs/search?pr=1" {
		t.Errorf("a relative next link should resolve on the same site, got %q", got)
	}
	for _, bad := range []string{"https://evil.example/jobs", "http://careers-acme.icims.com/jobs", "http://127.0.0.1:9/x", "//evil.example/x"} {
		if got := icimsSameSite("https://careers-acme.icims.com/jobs/search", bad); got != "" {
			t.Errorf("%q must not be followed, got %q", bad, got)
		}
	}
	page := `<div class="iCIMS_JobCardItem"><a href="https://evil.example/jobs/9/x/job"><h3><span>Bad</span></h3></a></div>`
	if postings, _ := parseICIMSPage(page, "careers-acme"); len(postings) != 0 {
		t.Errorf("a card linking off-site should be skipped, got %d", len(postings))
	}
}
