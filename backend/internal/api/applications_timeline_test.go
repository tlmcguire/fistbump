package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestRoleOfIsDeterministic(t *testing.T) {
	cases := map[string]string{
		"Senior Software Engineer":      "engineer",
		"UI Engineer":                   "engineer", // engineer wins over designer
		"DevOps Engineer":               "engineer",
		"Developer Advocate":            "engineer",
		"Site Reliability Engineer":     "engineer",
		"UX Designer":                   "designer",
		"Design Lead":                   "designer",
		"Graphic Design Contractor":     "designer",
		"Data Analyst":                  "analyst",
		"Business Intelligence Analyst": "analyst",
		"Retail Associate":              "other",
		"Product Manager":               "other",
		"District Manager, Retail Ops":  "other",
	}
	for title, want := range cases {
		if got := roleOf(title); got != want {
			t.Errorf("roleOf(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestStageFromStatusDetail(t *testing.T) {
	cases := map[string]string{
		"Applied → Interviewing": "Interviewing",
		"Interviewing → Offered": "Offered",
		"moved to Applied":       "Applied",
		"moved to Interviewing":  "Interviewing",
		"Saved":                  "",
		"":                       "",
	}
	for detail, want := range cases {
		if got := stageFromStatusDetail(detail); got != want {
			t.Errorf("stageFromStatusDetail(%q) = %q, want %q", detail, got, want)
		}
	}
}

// Sparse weeks, hand-computed buckets: two applications in the week of 2026-12-01, an empty week of 2026-12-14, one
// application in the current week of December 14, 2026. An application without a date_applied stays out of the timeline.
func TestBuildTimelineSparseWeeks(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) // a Monday
	reached := models.Application{ID: 2, Status: "Rejected"}
	eventsByApp := map[int64][]models.ApplicationEvent{
		2: {{ID: 2, ApplicationID: 2, Kind: store.AppEventStatus, Detail: "Applied → Interviewing", CreatedAt: "2026-12-03T09:00:00Z"}},
	}
	apps := []models.Application{
		{ID: 1, Status: "Interviewing", DateApplied: strptr("2026-11-30")},
		{ID: 2, Status: "Rejected", DateApplied: strptr("2026-12-02")},
		{ID: 3, Status: "Saved", DateApplied: strptr("2026-12-14")},
		{ID: 4, Status: "Interviewing"}, // no date_applied: not in the timeline
	}
	_ = reached

	out := buildTimeline(apps, eventsByApp, now)
	if len(out) != 3 {
		t.Fatalf("expected 3 weeks (sparse week filled), got %d: %+v", len(out), out)
	}
	// Week of 2026-11-30: two applied, both responded (one current status, one logged move).
	w0 := out[0]
	if w0.Week != "2026-11-30" || w0.Applied != 2 || w0.Responded != 2 || w0.ResponseRate != 1 {
		t.Errorf("week 1: %+v", w0)
	}
	// Week of 2026-12-07: zero-filled, rate 0.
	w1 := out[1]
	if w1.Week != "2026-12-07" || w1.Applied != 0 || w1.Responded != 0 || w1.ResponseRate != 0 {
		t.Errorf("week 2: %+v", w1)
	}
	// Current week: one applied, none responded.
	w2 := out[2]
	if w2.Week != "2026-12-14" || w2.Applied != 1 || w2.Responded != 0 || w2.ResponseRate != 0 {
		t.Errorf("week 3: %+v", w2)
	}
	// Rolling rates: week 1 sees only itself (1.0); week 2 sees week 1 (1.0); week 3 sees weeks 1
	// and 3 (1.0 and 0) → 0.5.
	if w0.RollingRate == nil || *w0.RollingRate != 1 {
		t.Errorf("rolling week 1: %v", w0.RollingRate)
	}
	if w1.RollingRate == nil || *w1.RollingRate != 1 {
		t.Errorf("rolling week 2: %v", w1.RollingRate)
	}
	if w2.RollingRate == nil || *w2.RollingRate != 0.5 {
		t.Errorf("rolling week 3: %v", w2.RollingRate)
	}
}

func TestBuildTimelineNoAppliedDates(t *testing.T) {
	apps := []models.Application{{ID: 1, Status: "Saved"}, {ID: 2, Status: "Applied"}}
	if out := buildTimeline(apps, nil, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)); len(out) != 0 {
		t.Fatalf("expected empty timeline, got %+v", out)
	}
}

func TestBuildByRole(t *testing.T) {
	eventsByApp := map[int64][]models.ApplicationEvent{}
	apps := []models.Application{
		{ID: 1, PositionTitle: "Senior Software Engineer", Status: "Interviewing"},
		{ID: 2, PositionTitle: "Staff Software Engineer", Status: "Applied"},
		{ID: 3, PositionTitle: "UX Designer", Status: "Rejected"},
		{ID: 4, PositionTitle: "Data Analyst", Status: "Saved"},
	}
	out := buildByRole(apps, eventsByApp)
	if len(out) != 3 {
		t.Fatalf("expected 3 roles, got %+v", out)
	}
	// engineer first with two applications; tie-break after that is alphabetical.
	if out[0].Role != "engineer" || out[0].Applications != 2 || out[0].Responded != 1 || out[0].ResponseRate != 0.5 {
		t.Errorf("engineer bucket: %+v", out[0])
	}
	if out[1].Role != "analyst" && out[1].Role != "designer" {
		t.Fatalf("unexpected order: %+v", out)
	}
}

// Item 46: applications grouped by the source of the job they came from. A job with no source is
// shown as "unknown", and the buckets add up to every application so nothing is double-counted.
func TestBuildBySource(t *testing.T) {
	eventsByApp := map[int64][]models.ApplicationEvent{
		// rejected after an interview still counts as a response, from the logged move.
		5: {{Kind: store.AppEventStatus, Detail: "Applied → Interviewing"}},
	}
	apps := []models.Application{
		{ID: 1, JobID: 10, Status: "Interviewing"}, // greenhouse, responded
		{ID: 2, JobID: 11, Status: "Applied"},      // greenhouse, no response
		{ID: 3, JobID: 12, Status: "Offered"},      // lever, responded
		{ID: 4, JobID: 13, Status: "Rejected"},     // no source -> unknown
		{ID: 5, JobID: 14, Status: "Rejected"},     // greenhouse, responded via the event log
	}
	sources := map[int64]string{10: "greenhouse", 11: "greenhouse", 12: "lever", 14: "greenhouse"}
	out := buildBySource(apps, eventsByApp, sources)
	if len(out) != 3 {
		t.Fatalf("expected 3 sources, got %+v", out)
	}
	// greenhouse first with three applications, two of them responses.
	if out[0].Source != "greenhouse" || out[0].Applications != 3 || out[0].Responded != 2 {
		t.Errorf("greenhouse bucket: %+v", out[0])
	}
	if want := 0.667; out[0].ResponseRate != want {
		t.Errorf("greenhouse rate = %v, want %v", out[0].ResponseRate, want)
	}
	// the tie at one application breaks alphabetically: lever, then unknown.
	if out[1].Source != "lever" || out[1].Responded != 1 || out[1].ResponseRate != 1 {
		t.Errorf("lever bucket: %+v", out[1])
	}
	if out[2].Source != "unknown" || out[2].Applications != 1 || out[2].Responded != 0 {
		t.Errorf("unknown bucket: %+v", out[2])
	}
	// no double counting: the buckets add up to every application.
	total := 0
	for _, b := range out {
		total += b.Applications
	}
	if total != len(apps) {
		t.Errorf("buckets total %d, want %d", total, len(apps))
	}
}

func TestBuildTimeToResponse(t *testing.T) {
	eventsByApp := map[int64][]models.ApplicationEvent{
		1: {
			{ID: 2, ApplicationID: 1, Kind: store.AppEventStatus, Detail: "Applied → Interviewing", CreatedAt: "2026-12-11T00:00:00Z"},
		},
		2: {
			{ID: 2, ApplicationID: 2, Kind: store.AppEventStatus, Detail: "Saved → Applied", CreatedAt: "2026-12-05T00:00:00Z"},
		},
	}
	apps := []models.Application{
		{ID: 1, Status: "Interviewing", DateApplied: strptr("2026-12-01")}, // 10 days to response
		{ID: 2, Status: "Applied", DateApplied: strptr("2026-12-01")},      // no response logged: excluded
		{ID: 3, Status: "Interviewing"},                                    // no date: excluded
	}
	got := buildTimeToResponse(apps, eventsByApp)
	if got.Count != 1 || got.AvgDays != 10 {
		t.Fatalf("expected count 1 avg 10, got %+v", got)
	}
}

func TestBuildTimeInStage(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	eventsByApp := map[int64][]models.ApplicationEvent{
		1: {
			{ID: 1, ApplicationID: 1, Kind: store.AppEventCreated, Detail: "Saved", CreatedAt: "2026-12-01T00:00:00Z"},
			{ID: 2, ApplicationID: 1, Kind: store.AppEventStatus, Detail: "Saved → Applied", CreatedAt: "2026-12-06T00:00:00Z"},
		},
	}
	apps := []models.Application{
		{ID: 1, Status: "Applied", DateApplied: strptr("2026-12-01"), CreatedAt: "2026-12-01T00:00:00Z"},
		{ID: 2, Status: "Applied", DateApplied: strptr("2026-12-01")}, // legacy, no log: date_applied fallback
	}
	got := buildTimeInStage(apps, eventsByApp, now)
	// Logged app: Saved 12-01→12-06 = 5 days; Applied 12-06→12-16 = 10 days.
	// Legacy app: Applied 12-01→12-16 = 15 days. Applied average = (10+15)/2 = 12.5.
	if got["Saved"] != 5 {
		t.Errorf("Saved: %v", got["Saved"])
	}
	if got["Applied"] != 12.5 {
		t.Errorf("Applied: %v", got["Applied"])
	}
}

func TestApplicationsStatsTimelineEndpoint(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"})
	if rec.Code != http.StatusOK {
		t.Fatalf("put profile: %d %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": "Acme", "position_title": "Backend Engineer", "source": "manual",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create job: %d %s", rec.Code, rec.Body.String())
	}
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)

	// Applied last week, Monday: the timeline must include that week even though it is in the past.
	lastMonday := weekStart(time.Now().UTC()).AddDate(0, 0, -7).Format(dayLayout)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{
		"job_id": job.ID, "status": "Applied", "date_applied": lastMonday,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create app: %d %s", rec.Code, rec.Body.String())
	}

	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/stats", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}
	var stats struct {
		Timeline []weekBucket `json:"timeline"`
		ByRole   []roleBucket `json:"by_role"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode stats: %v", err)
	}
	found := false
	for _, b := range stats.Timeline {
		if b.Week == lastMonday && b.Applied == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("timeline missing week %s: %+v", lastMonday, stats.Timeline)
	}
	if len(stats.ByRole) != 1 || stats.ByRole[0].Role != "engineer" {
		t.Fatalf("by_role: %+v", stats.ByRole)
	}
}

func strptr(s string) *string { return &s }
