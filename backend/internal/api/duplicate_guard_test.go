package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func TestGuardNormalization(t *testing.T) {
	same := [][2]string{
		{"Sr. Software Engineer", "Senior Software Engineer"},
		{"Senior Software Engineer (Remote)", "Software Engineer, Senior"},
		{"Data & Analytics Engineer", "Data and Analytics Engineer"},
		{"Software Engineer - Backend", "Backend Software Engineer"},
		{"Mgr, Product", "Product Manager"},
	}
	for _, c := range same {
		if guardTitle(c[0]) != guardTitle(c[1]) {
			t.Errorf("titles %q and %q should match (%q vs %q)", c[0], c[1], guardTitle(c[0]), guardTitle(c[1]))
		}
	}
	different := [][2]string{
		{"Software Engineer", "Senior Software Engineer"},
		{"Backend Engineer", "Frontend Engineer"},
		{"Engineer II", "Engineer III"},
		{"Product Manager", "Product Designer"},
	}
	for _, c := range different {
		if guardTitle(c[0]) == guardTitle(c[1]) {
			t.Errorf("titles %q and %q must not match", c[0], c[1])
		}
	}
	if guardCompany("Acme, Inc.") != guardCompany("ACME") || guardCompany("Acme Corp") != "acme" {
		t.Errorf("company suffixes not folded: %q %q", guardCompany("Acme, Inc."), guardCompany("Acme Corp"))
	}
	if guardCompany("Acme") == guardCompany("Acme Labs") {
		t.Error("Acme and Acme Labs are different companies")
	}
}

func TestSimilarApplicationsFor(t *testing.T) {
	d := func(s string) *string { return &s }
	apps := []models.Application{
		{ID: 1, JobID: 10, CompanyName: "Acme, Inc.", PositionTitle: "Sr. Backend Engineer", Status: "Applied", DateApplied: d("2026-12-03")},
		{ID: 2, JobID: 11, CompanyName: "Acme", PositionTitle: "Frontend Engineer", Status: "Applied"},         // same company, other role
		{ID: 3, JobID: 12, CompanyName: "Globex", PositionTitle: "Senior Backend Engineer", Status: "Applied"}, // same role, other company
		{ID: 4, JobID: 13, CompanyName: "Acme", PositionTitle: "Backend Engineer", Status: "Applied"},          // other seniority
		{ID: 5, JobID: 14, CompanyName: "ACME", PositionTitle: "Backend Engineer, Senior", Status: "Saved"},    // never sent
		{ID: 6, JobID: 15, CompanyName: "Acme", PositionTitle: "Senior Backend Engineer (US)", Status: "Rejected", DateApplied: d("2026-10-01")},
	}
	job := models.Job{ID: 99, CompanyName: "Acme", PositionTitle: "Senior Backend Engineer", ListingURL: ptrString("https://acme.example/new-link")}
	got := similarApplicationsFor(job, apps)
	if len(got) != 2 || got[0].ApplicationID != 1 || got[1].ApplicationID != 6 {
		t.Fatalf("matches = %+v, want applications 1 then 6", got)
	}
	// The job's own application is never its own duplicate.
	own := models.Job{ID: 10, CompanyName: "Acme", PositionTitle: "Senior Backend Engineer"}
	for _, m := range similarApplicationsFor(own, apps) {
		if m.JobID == 10 {
			t.Errorf("job matched its own application: %+v", m)
		}
	}
	if got := similarApplicationsFor(models.Job{ID: 1, CompanyName: "", PositionTitle: ""}, apps); len(got) != 0 {
		t.Errorf("blank job matched %+v", got)
	}
}

func ptrString(s string) *string { return &s }

func TestSimilarApplicationsRoute(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada", "skills": []string{"go"}}); rec.Code != http.StatusOK {
		t.Fatalf("profile: %d", rec.Code)
	}
	mk := func(company, title, url string) int64 {
		rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": company, "position_title": title,
			"source": "manual", "listing_url": url})
		if rec.Code != http.StatusCreated {
			t.Fatalf("job: %d %s", rec.Code, rec.Body.String())
		}
		var j struct{ ID int64 }
		_ = json.Unmarshal(rec.Body.Bytes(), &j)
		return j.ID
	}
	first := mk("Acme", "Sr. Data Engineer", "https://acme.example/jobs/1")
	if rec := apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": first, "status": "Applied", "date_applied": "2026-12-03"}); rec.Code != http.StatusCreated {
		t.Fatalf("app: %d %s", rec.Code, rec.Body.String())
	}
	repost := mk("Acme Inc", "Senior Data Engineer", "https://acme.example/jobs/777")
	other := mk("Acme", "Data Analyst", "https://acme.example/jobs/2")

	ask := func(id int64) []similarApplication {
		rec := apiJSON(t, s, http.MethodGet, "/v1/jobs/"+itoa(int(id))+"/similar-applications", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("similar: %d %s", rec.Code, rec.Body.String())
		}
		var out struct{ Matches []similarApplication }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Matches
	}
	if m := ask(repost); len(m) != 1 || m[0].JobID != first || m[0].Status != "Applied" || m[0].DateApplied == nil || *m[0].DateApplied != "2026-12-03" {
		t.Errorf("repost matches = %+v", m)
	}
	if m := ask(other); len(m) != 0 {
		t.Errorf("different role matched: %+v", m)
	}
	if m := ask(first); len(m) != 0 {
		t.Errorf("job matched itself: %+v", m)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/jobs/9999/similar-applications", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job = %d, want 404", rec.Code)
	}
}
