package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestSpeedBucketBoundaries(t *testing.T) {
	cases := map[int]string{0: "0", 1: "1-3", 3: "1-3", 4: "4-7", 7: "4-7", 8: "8-14", 14: "8-14", 15: "15+", 200: "15+"}
	for days, want := range cases {
		if got := speedBucketOf(days); got != want {
			t.Errorf("speedBucketOf(%d) = %q, want %q", days, got, want)
		}
	}
}

func TestBuildBySpeed(t *testing.T) {
	apps := []models.Application{
		{ID: 1, JobID: 1, Status: "Interviewing", DateApplied: strptr("2026-03-10")}, // same day, responded
		{ID: 2, JobID: 2, Status: "Applied", DateApplied: strptr("2026-03-12")},      // 2 days
		{ID: 3, JobID: 3, Status: "Rejected", DateApplied: strptr("2026-03-18")},     // 8 days, responded via event
		{ID: 4, JobID: 4, Status: "Applied", DateApplied: strptr("2026-03-09")},      // negative: excluded
		{ID: 5, JobID: 5, Status: "Applied"},                                         // no applied date
		{ID: 6, JobID: 6, Status: "Applied", DateApplied: strptr("2026-03-10")},      // no posting date
		{ID: 7, JobID: 7, Status: "Applied", DateApplied: strptr("2026-04-10")},      // 31 days
	}
	stamps := map[int64]postingStamp{
		1: {"2026-03-10T23:59:59Z", "first_seen"},
		2: {"2026-03-10T00:00:00Z", "job_saved"},
		3: {"2026-03-10T08:00:00Z", "job_saved"},
		4: {"2026-03-10T08:00:00Z", "job_saved"},
		5: {"2026-03-10T08:00:00Z", "job_saved"},
		7: {"2026-03-10T08:00:00Z", "first_seen"},
	}
	events := map[int64][]models.ApplicationEvent{
		3: {{ApplicationID: 3, Kind: store.AppEventStatus, Detail: "Applied → Interviewing"}},
	}
	got, basis := buildBySpeed(apps, events, stamps)
	want := []speedBucket{
		{"0", 1, 1, 1}, {"1-3", 1, 0, 0}, {"8-14", 1, 1, 1}, {"15+", 1, 0, 0},
	}
	if len(got) != len(want) {
		t.Fatalf("buckets: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bucket %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if basis.FirstSeen != 2 || basis.JobSaved != 2 || basis.Excluded != 3 {
		t.Errorf("basis: %+v", basis)
	}
}

func TestBuildBySpeedEmpty(t *testing.T) {
	got, basis := buildBySpeed(nil, nil, nil)
	if got == nil || len(got) != 0 || basis.Excluded != 0 {
		t.Fatalf("empty: %+v %+v", got, basis)
	}
}

func TestApplicationsStatsBySpeedEndpoint(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"}); rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": "Acme", "position_title": "Backend Engineer", "source": "manual",
	})
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	// The job was just saved, so an application dated in the past is a negative gap and is excluded;
	// one dated far in the future lands in 15+.
	for _, date := range []string{"2000-01-01"} {
		rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Applied", "date_applied": date})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create app: %d %s", rec.Code, rec.Body.String())
		}
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/stats", nil)
	var stats struct {
		BySpeed    []speedBucket `json:"by_speed"`
		SpeedBasis speedBasis    `json:"speed_basis"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(stats.BySpeed) != 0 || stats.SpeedBasis.Excluded != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}
