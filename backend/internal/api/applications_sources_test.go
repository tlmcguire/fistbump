package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestSourceFamily(t *testing.T) {
	cat := "catalog"
	tok := "acme-co"
	cases := []struct {
		source string
		board  *string
		want   string
	}{
		{"greenhouse", &tok, "greenhouse"},
		{"Lever", nil, "lever"},
		{"ashby", nil, "ashby"},
		{"smartrecruiters", &tok, "smartrecruiters"},
		{"icims", nil, "icims"},
		{"remotive", nil, "feeds"},
		{"adzuna", nil, "feeds"},
		{"community", nil, "community"},
		{"pasted", &cat, "catalog"}, // the catalog is stored as a pasted job on the catalog board
		{"catalog", nil, "catalog"},
		{"pasted", nil, "pasted"},
		{"manual", nil, "pasted"},
		{"", nil, "pasted"},
		{"somethingnew", nil, "other"},
	}
	for _, c := range cases {
		if got := sourceFamily(c.source, c.board); got != c.want {
			t.Errorf("sourceFamily(%q, %v) = %q, want %q", c.source, c.board, got, c.want)
		}
	}
}

func TestBuildBySource(t *testing.T) {
	trashed := "2026-12-01T00:00:00Z"
	jobs := []models.Job{
		{ID: 1, Source: "greenhouse", ReqTechSkills: []string{"go"}},
		{ID: 2, Source: "greenhouse", ReqTechSkills: []string{"go", "sql"}},
		{ID: 3, Source: "greenhouse", ReqTechSkills: []string{}}, // no skills: counted, not in the fit
		{ID: 4, Source: "lever", ReqTechSkills: []string{"go"}},
		{ID: 5, Source: "pasted", ReqTechSkills: []string{"go"}},
		{ID: 6, Source: "lever", TrashedAt: &trashed, ReqTechSkills: []string{"go"}}, // trashed: not a saved job
	}
	fit := func(j models.Job) (float64, bool) {
		if len(j.ReqTechSkills) == 0 {
			return 0, false
		}
		return float64(100 / len(j.ReqTechSkills)), true // go -> 100, go+sql -> 50
	}
	apps := []models.Application{
		{ID: 1, JobID: 1, Status: "Interviewing"},
		{ID: 2, JobID: 2, Status: "Rejected"}, // replied before the rejection
		{ID: 3, JobID: 3, Status: "Applied"},
		{ID: 4, JobID: 4, Status: "Saved"},                                    // never sent
		{ID: 5, JobID: 6, Status: "Offered"},                                  // application survives its trashed job
		{ID: 6, JobID: 5, Status: "Saved", DateApplied: strptr("2026-12-01")}, // a date applied means sent
	}
	events := map[int64][]models.ApplicationEvent{
		2: {{ApplicationID: 2, Kind: store.AppEventStatus, Detail: "Interviewing → Offered"}},
	}
	out := buildBySource(jobs, apps, events, fit)
	by := map[string]sourceBucket{}
	for _, b := range out {
		by[b.Source] = b
	}
	gh := by["greenhouse"]
	if gh.Jobs != 3 || gh.FitJobs != 2 || gh.AvgFit == nil || *gh.AvgFit != 75 {
		t.Errorf("greenhouse jobs/fit: %+v", gh)
	}
	if gh.Applied != 3 || gh.Responded != 2 || gh.Offers != 1 || gh.ResponseRate != 0.667 || !gh.SmallSample {
		t.Errorf("greenhouse applications: %+v", gh)
	}
	lv := by["lever"]
	if lv.Jobs != 1 || lv.Applied != 1 || lv.Responded != 1 || lv.Offers != 1 || lv.ResponseRate != 1 {
		t.Errorf("lever: %+v", lv)
	}
	pa := by["pasted"]
	if pa.Jobs != 1 || pa.Applied != 1 || pa.Responded != 0 || pa.ResponseRate != 0 {
		t.Errorf("pasted: %+v", pa)
	}
	if out[0].Source != "greenhouse" {
		t.Errorf("most applications first, got %s", out[0].Source)
	}
}

func TestBuildBySourceNoFitAndNoApplications(t *testing.T) {
	jobs := []models.Job{{ID: 1, Source: "manual", ReqTechSkills: []string{"go"}}}
	out := buildBySource(jobs, nil, nil, nil)
	if len(out) != 1 || out[0].Source != "pasted" || out[0].Jobs != 1 || out[0].AvgFit != nil || out[0].Applied != 0 || out[0].ResponseRate != 0 {
		t.Fatalf("got %+v", out)
	}
	if got := buildBySource(nil, nil, nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("empty input must give an empty, non-nil list: %#v", got)
	}
}

func TestBuildBySourceSampleLabel(t *testing.T) {
	jobs := []models.Job{{ID: 1, Source: "ashby"}}
	var apps []models.Application
	for i := 0; i < 5; i++ {
		apps = append(apps, models.Application{ID: int64(i + 1), JobID: 1, Status: "Applied"})
	}
	if out := buildBySource(jobs, apps[:4], nil, nil); !out[0].SmallSample {
		t.Errorf("4 applications is a small sample: %+v", out[0])
	}
	if out := buildBySource(jobs, apps, nil, nil); out[0].SmallSample {
		t.Errorf("5 applications is not a small sample: %+v", out[0])
	}
}

func TestApplicationsStatsBySourceEndpoint(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodGet, "/v1/applications/stats", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}
	var empty struct {
		BySource []sourceBucket `json:"by_source"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &empty)
	if empty.BySource == nil || len(empty.BySource) != 0 {
		t.Fatalf("empty database must give by_source []: %s", rec.Body.String())
	}

	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": "Acme", "position_title": "Backend Engineer", "source": "manual",
	})
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Interviewing"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create app: %d %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/stats", nil)
	var stats struct {
		BySource []sourceBucket `json:"by_source"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &stats)
	if len(stats.BySource) != 1 || stats.BySource[0].Source != "pasted" || stats.BySource[0].Applied != 1 || stats.BySource[0].Responded != 1 {
		t.Fatalf("by_source: %s", rec.Body.String())
	}
}
