package feeds

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fake(t *testing.T, source string, h http.HandlerFunc) (*Client, *int) {
	t.Helper()
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++; h(w, r) }))
	t.Cleanup(srv.Close)
	return &Client{HTTP: srv.Client(), Hosts: map[string]string{source: srv.URL}}, &hits
}

func TestKeylessFeedsAreReadOnceAndKept(t *testing.T) {
	c, hits := fake(t, Remotive, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"jobs":[{"id":7,"url":"https://remotive.com/remote-jobs/x","title":"Engineer","company_name":"Acme","publication_date":"2026-11-30T10:00:00","description":"<ul><li>Go</li></ul>"},{"id":8,"url":"http://insecure.example/x","title":"Bad link"}]}`))
	})
	for i := 0; i < 3; i++ {
		list, err := c.Fetch(context.Background(), Remotive, Request{Keywords: []string{"anything"}})
		if err != nil || len(list) != 1 || list[0].Board != "remotive" || list[0].WorkMode != "Remote" || !strings.Contains(list[0].RawText, "- Go") {
			t.Fatalf("list: %v %+v", err, list)
		}
	}
	if *hits != 1 {
		t.Fatalf("a whole feed is read once for six hours, got %d requests", *hits)
	}
	if p, ok := c.Find(Remotive, "7"); !ok || p.PositionTitle != "Engineer" {
		t.Fatal("a kept posting can be found to save it")
	}
}

func TestArbeitnowEscapedMarkupAndEpoch(t *testing.T) {
	c, _ := fake(t, Arbeitnow, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"slug":"s","company_name":"Co","title":"Dev","description":"&lt;p&gt;Hello &lt;b&gt;world&lt;/b&gt;&lt;/p&gt;","remote":true,"url":"https://www.arbeitnow.com/jobs/s","location":"Berlin","created_at":1796302523}]}`))
	})
	list, err := c.Fetch(context.Background(), Arbeitnow, Request{})
	if err != nil || len(list) != 1 || !strings.Contains(list[0].RawText, "Hello world") || list[0].UpdatedAt.IsZero() || list[0].WorkMode != "Remote" {
		t.Fatalf("%v %+v", err, list)
	}
}

func TestHimalayasSalaryAndCursor(t *testing.T) {
	calls := 0
	c, _ := fake(t, Himalayas, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Write([]byte(`{"nextCursor":"abc","jobs":[{"title":"A","companyName":"Co","description":"<p>x</p>","applicationLink":"https://himalayas.app/companies/co/jobs/a","minSalary":100000,"maxSalary":120000,"salaryPeriod":"annual","currency":"USD","locationRestrictions":["Canada"],"pubDate":1796304121}]}`))
			return
		}
		if r.URL.Query().Get("cursor") != "abc" {
			t.Errorf("the cursor is passed on: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`{"nextCursor":"","jobs":[{"title":"B","companyName":"Co","applicationLink":"https://himalayas.app/companies/co/jobs/b","pubDate":1796304121}]}`))
	})
	list, err := c.Fetch(context.Background(), Himalayas, Request{})
	if err != nil || len(list) != 2 || list[0].PayMin != 100000 || list[0].Location != "Remote, Canada" {
		t.Fatalf("%v %+v", err, list)
	}
}

func TestKeyedFeedsNeedKeysAndSendThem(t *testing.T) {
	c, _ := fake(t, USAJobs, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization-Key") != "k" || r.Header.Get("User-Agent") != "me@example.com" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("Keyword") != "analyst" {
			t.Errorf("keywords are sent: %s", r.URL.RawQuery)
		}
		w.Write([]byte(`{"SearchResult":{"SearchResultItems":[{"MatchedObjectDescriptor":{"PositionID":"P1","PositionTitle":"Data Analyst","PositionURI":"https://www.usajobs.gov/job/1","PositionLocationDisplay":"Washington, DC","OrganizationName":"Agency","DepartmentName":"Dept","PublicationStartDate":"2026-11-20T00:00:00.0000","PositionRemuneration":[{"MinimumRange":"80000","MaximumRange":"120000","RateIntervalCode":"Per Year"}],"UserArea":{"Details":{"JobSummary":"Analyze data","MajorDuties":"SQL reports"}}}}]}}`))
	})
	if _, err := c.Fetch(context.Background(), USAJobs, Request{Keywords: []string{"analyst"}}); err != ErrNeedsKey {
		t.Fatalf("no key: %v", err)
	}
	if _, err := c.Fetch(context.Background(), USAJobs, Request{Keywords: []string{"analyst"}, Keys: Keys{USAJobsKey: "wrong", USAJobsEmail: "me@example.com"}}); err != ErrBadKey {
		t.Fatalf("a refused key: %v", err)
	}
	list, err := c.Fetch(context.Background(), USAJobs, Request{Keywords: []string{"analyst"}, Keys: Keys{USAJobsKey: "k", USAJobsEmail: "me@example.com"}})
	if err != nil || len(list) != 1 || list[0].PayMax != 120000 || list[0].CompanyName != "Agency" || !strings.Contains(list[0].RawText, "SQL reports") {
		t.Fatalf("%v %+v", err, list)
	}
}

func TestAdzuna(t *testing.T) {
	c, _ := fake(t, Adzuna, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/jobs/gb/search/1") || r.URL.Query().Get("app_id") != "id" {
			t.Errorf("path or id: %s", r.URL.String())
		}
		w.Write([]byte(`{"results":[{"id":"9","title":"Nurse","description":"Care for patients","redirect_url":"https://www.adzuna.co.uk/land/ad/9","created":"2026-11-30T09:00:00Z","company":{"display_name":"NHS"},"location":{"display_name":"Leeds"},"salary_min":30000,"salary_max":40000}]}`))
	})
	list, err := c.Fetch(context.Background(), Adzuna, Request{Keywords: []string{"nurse"}, Keys: Keys{AdzunaID: "id", AdzunaKey: "key", AdzunaCountry: "GB"}})
	if err != nil || len(list) != 1 || list[0].CompanyName != "NHS" || list[0].PayMax != 0 { // pay is read only for US listings, which are in dollars
		t.Fatalf("%v %+v", err, list)
	}
}
