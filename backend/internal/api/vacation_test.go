package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func settingsMap(t *testing.T, s *Server) map[string]any {
	t.Helper()
	var out map[string]any
	rec := apiJSON(t, s, http.MethodGet, "/v1/settings", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Item 56: a pause with a resume date stays paused until that day, then resumes without a click and says
// what it missed.
func TestVacationAutoResume(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	saved, err := s.store.CreateSavedSearch(ctx, "Go jobs", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	// due three days ago and every 24 hours since: four runs would have happened
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now.Add(-72*time.Hour)); err != nil {
		t.Fatal(err)
	}
	put := func(v map[string]string) int { return apiJSON(t, s, http.MethodPut, "/v1/settings", v).Code }
	if put(map[string]string{"search.schedules_resume_on": "not a date"}) != 422 {
		t.Error("bad date accepted")
	}
	tomorrow := time.Now().Add(24 * time.Hour).Format("2006-01-02")
	if put(map[string]string{"search.schedules_paused": "on", "search.schedules_resume_on": tomorrow}) != 200 {
		t.Fatal("pause with date")
	}
	if _, err := s.store.ClaimSavedSearch(ctx, now); err != store.ErrNotFound {
		t.Fatalf("claimable before the resume date: %v", err)
	}
	if v := settingsMap(t, s); v["search.schedules_paused"] != "on" || v["search.schedules_resume_on"] != tomorrow || v["search.schedules_away_summary"] != "" {
		t.Fatalf("still paused expected: %+v", v)
	}

	// the resume date comes (set it to today): the next read resumes, no manual action
	today := time.Now().Format("2006-01-02")
	if put(map[string]string{"search.schedules_resume_on": today}) != 200 {
		t.Fatal("set today")
	}
	v := settingsMap(t, s)
	if v["search.schedules_paused"] != "off" || v["search.schedules_resume_on"] != "" {
		t.Fatalf("did not auto-resume: %+v", v)
	}
	summary, _ := v["search.schedules_away_summary"].(string)
	var sum struct {
		TotalRuns int `json:"total_runs"`
		Missed    []struct {
			Name string `json:"name"`
			Runs int    `json:"runs"`
		} `json:"missed"`
	}
	if err := json.Unmarshal([]byte(summary), &sum); err != nil || len(sum.Missed) != 1 || sum.Missed[0].Name != "Go jobs" || sum.TotalRuns != 4 {
		t.Fatalf("summary = %q (%v)", summary, err)
	}
	if claim, err := s.store.ClaimSavedSearch(ctx, now); err != nil || claim.SearchID != saved.ID {
		t.Fatalf("not claimable after resuming: %+v %v", claim, err)
	}

	// dismissing the summary clears it
	if put(map[string]string{"search.schedules_away_summary": ""}) != 200 || settingsMap(t, s)["search.schedules_away_summary"] != "" {
		t.Error("summary not dismissed")
	}
}

// Resuming by hand also drops the date and lists what was missed; pausing again starts a clean summary.
func TestVacationManualResume(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	saved, _ := s.store.CreateSavedSearch(ctx, "Remote", `{"search-source":"catalog"}`, nil)
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 12, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	future := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]string{"search.schedules_paused": "on", "search.schedules_resume_on": future})
	apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]string{"search.schedules_paused": "off"})
	v := settingsMap(t, s)
	if v["search.schedules_resume_on"] != "" || !strings.Contains(v["search.schedules_away_summary"].(string), "Remote") {
		t.Fatalf("manual resume: %+v", v)
	}
	apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]string{"search.schedules_paused": "on"})
	if settingsMap(t, s)["search.schedules_away_summary"] != "" {
		t.Error("old summary survived a new pause")
	}
}
