package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func jev(id int64, kind, detail, at string) models.ApplicationEvent {
	return models.ApplicationEvent{ID: id, ApplicationID: 1, Kind: kind, Detail: detail, CreatedAt: at}
}

func strp(s string) *string { return &s }

func journeyKinds(j journeyResponse) []string {
	out := []string{}
	for _, s := range j.Steps {
		out = append(out, s.Kind)
	}
	return out
}

func eqStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Hand-computed: saved Dec 1, applied Dec 3 (the person's date, recorded on Dec 5), a note, interview Dec 15,
// offer Dec 20. now = Dec 24.
func TestBuildJourneyOrderGapsAndTotals(t *testing.T) {
	a := models.Application{ID: 1, Status: "Offered", DateApplied: strp("2026-12-03"), CreatedAt: "2026-12-01T10:00:00Z", CompanyName: "Acme", PositionTitle: "Analyst"}
	events := []models.ApplicationEvent{
		jev(1, store.AppEventCreated, "Saved", "2026-12-01T10:00:00Z"),
		jev(2, store.AppEventStatus, "Saved → Applied", "2026-12-05T09:00:00Z"),
		jev(3, store.AppEventNotes, "Referral from Sam", "2026-12-06T09:00:00Z"),
		jev(4, store.AppEventStatus, "Applied → Interviewing", "2026-12-15T09:00:00Z"),
		jev(5, store.AppEventStatus, "Interviewing → Offered", "2026-12-20T09:00:00Z"),
	}
	j := buildJourney(a, events, time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	if got, want := journeyKinds(j), []string{"saved", "applied", "note", "interviewing", "offered"}; !eqStrings(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	gaps := []int{}
	for _, s := range j.Steps {
		gaps = append(gaps, s.GapDays)
	}
	wantGaps := []int{0, 2, 3, 9, 5}
	for i := range wantGaps {
		if gaps[i] != wantGaps[i] {
			t.Fatalf("gaps = %v, want %v", gaps, wantGaps)
		}
	}
	if j.Steps[1].At != "2026-12-03T00:00:00Z" || j.Steps[1].Detail != "Recorded 2026-12-05" {
		t.Fatalf("applied step = %+v", j.Steps[1])
	}
	if j.Totals.TotalDays != 19 {
		t.Fatalf("total days = %d", j.Totals.TotalDays)
	}
	if j.Totals.DaysToFirstResponse == nil || *j.Totals.DaysToFirstResponse != 12 {
		t.Fatalf("first response = %v", j.Totals.DaysToFirstResponse)
	}
	// Saved Dec1→Dec3 = 2, Applied Dec3→Dec15 = 12, Interviewing Dec15→Dec20 = 5, Offered Dec20→Dec24 = 4
	want := map[string]int{"Saved": 2, "Applied": 12, "Interviewing": 5, "Offered": 4}
	for stage, days := range want {
		if j.Totals.DaysInStage[stage] != days {
			t.Fatalf("days in %s = %d, want %d (%v)", stage, j.Totals.DaysInStage[stage], days, j.Totals.DaysInStage)
		}
	}
	if j.Totals.DaysSinceLastStep != 4 {
		t.Fatalf("waiting = %d", j.Totals.DaysSinceLastStep)
	}
}

// An import with an applied status but no date and no log: only the saved step, plus a warning. Nothing is guessed.
func TestBuildJourneyMissingDates(t *testing.T) {
	a := models.Application{ID: 1, Status: "Applied", CreatedAt: "2026-12-01T10:00:00Z"}
	j := buildJourney(a, nil, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
	if got := journeyKinds(j); !eqStrings(got, []string{"saved"}) {
		t.Fatalf("kinds = %v", got)
	}
	if len(j.Warnings) != 1 || j.Totals.DaysToFirstResponse != nil {
		t.Fatalf("warnings=%v response=%v", j.Warnings, j.Totals.DaysToFirstResponse)
	}
	if j.Totals.DaysSinceLastStep != 10 {
		t.Fatalf("waiting = %d", j.Totals.DaysSinceLastStep)
	}

	// no created_at at all, an unreadable event stamp: both named, neither crashes
	bad := models.Application{ID: 1, Status: "Saved"}
	j = buildJourney(bad, []models.ApplicationEvent{jev(1, store.AppEventNotes, "x", "garbage")}, time.Now().UTC())
	if len(j.Steps) != 0 || len(j.Warnings) != 2 {
		t.Fatalf("steps=%v warnings=%v", j.Steps, j.Warnings)
	}
}

// A date_applied with no logged move still becomes the applied step.
func TestBuildJourneyAppliedDateWithoutEvent(t *testing.T) {
	a := models.Application{ID: 1, Status: "Applied", DateApplied: strp("2026-12-04"), CreatedAt: "2026-12-01T10:00:00Z"}
	j := buildJourney(a, nil, time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	if got := journeyKinds(j); !eqStrings(got, []string{"saved", "applied"}) || j.Steps[1].GapDays != 3 {
		t.Fatalf("steps = %+v", j.Steps)
	}
}

// Moves out of order: an offer withdrawn back to Interviewing, then a backdated applied date that predates the save.
func TestBuildJourneyOutOfOrder(t *testing.T) {
	a := models.Application{ID: 1, Status: "Interviewing", DateApplied: strp("2026-11-20"), CreatedAt: "2026-12-01T10:00:00Z"}
	events := []models.ApplicationEvent{
		jev(1, store.AppEventCreated, "Saved", "2026-12-01T10:00:00Z"),
		jev(2, store.AppEventStatus, "Saved → Applied", "2026-12-02T10:00:00Z"),
		jev(3, store.AppEventStatus, "Applied → Offered", "2026-12-04T10:00:00Z"),
		jev(4, store.AppEventStatus, "Offered → Interviewing", "2026-12-06T10:00:00Z"),
		// logged out of id order (clock change): still sorted by time
		jev(5, store.AppEventNotes, "Call booked", "2026-12-05T10:00:00Z"),
	}
	j := buildJourney(a, events, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	got := journeyKinds(j)
	want := []string{"saved", "applied", "offered", "note", "interviewing"}
	// the backdated applied date sorts before the save, but the saved step stays pinned first
	if j.Steps[0].Kind != "saved" || j.Steps[1].Kind != "applied" {
		t.Fatalf("kinds = %v", got)
	}
	if !eqStrings(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if j.Steps[1].GapDays != 0 {
		t.Fatalf("backdated gap = %d, want 0", j.Steps[1].GapDays)
	}
	if j.Steps[4].Kind != "interviewing" || j.Steps[4].Label != "Moved back to Interviewing" && j.Steps[4].Label != "Interviewing" {
		t.Fatalf("step = %+v", j.Steps[4])
	}
	for _, s := range j.Steps {
		if s.GapDays < 0 {
			t.Fatalf("negative gap in %+v", s)
		}
	}
}

// A rejected application ends on its rejection; Rejected never accrues time, and nothing is "waiting" on a response.
func TestBuildJourneyRejected(t *testing.T) {
	a := models.Application{ID: 1, Status: "Rejected", DateApplied: strp("2026-12-02"), CreatedAt: "2026-12-01T10:00:00Z"}
	events := []models.ApplicationEvent{
		jev(1, store.AppEventCreated, "Saved", "2026-12-01T10:00:00Z"),
		jev(2, store.AppEventStatus, "Saved → Applied", "2026-12-02T10:00:00Z"),
		jev(3, store.AppEventStatus, "Applied → Rejected", "2026-12-12T10:00:00Z"),
	}
	j := buildJourney(a, events, time.Date(2027, 1, 30, 0, 0, 0, 0, time.UTC))
	if got := journeyKinds(j); !eqStrings(got, []string{"saved", "applied", "rejected"}) {
		t.Fatalf("kinds = %v", got)
	}
	if j.Steps[2].GapDays != 10 {
		t.Fatalf("gap = %d", j.Steps[2].GapDays)
	}
	if _, ok := j.Totals.DaysInStage["Rejected"]; ok {
		t.Fatalf("rejected counted: %v", j.Totals.DaysInStage)
	}
	if j.Totals.DaysInStage["Applied"] != 10 || j.Totals.DaysToFirstResponse != nil {
		t.Fatalf("totals = %+v", j.Totals)
	}
}

func TestJourneyEndpoint(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace", "skills": []string{"go"}})
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": "Analyst", "source": "pasted", "raw_text": "Required: SQL"})
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID})
	var app struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &app)
	id := strconv.FormatInt(app.ID, 10)
	apiJSON(t, s, http.MethodPut, "/v1/applications/"+id, map[string]any{"status": "Applied"})
	apiJSON(t, s, http.MethodPut, "/v1/applications/"+id, map[string]any{"status": "Interviewing"})

	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/"+id+"/journey", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var j journeyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if got := journeyKinds(j); !eqStrings(got, []string{"saved", "applied", "interviewing"}) {
		t.Fatalf("kinds = %v", got)
	}
	if j.CompanyName != "Acme" || j.Totals.DaysToFirstResponse == nil {
		t.Fatalf("journey = %+v", j)
	}

	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/999999/journey", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown id status %d", rec.Code)
	}
}
