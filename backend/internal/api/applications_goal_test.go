package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// appsOn builds one application per date string.
func appsOn(dates ...string) []models.Application {
	out := []models.Application{}
	for i, d := range dates {
		d := d
		out = append(out, models.Application{ID: int64(i + 1), DateApplied: &d})
	}
	return out
}

func TestGoalZeroIsOff(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC) // Wednesday
	got := buildGoalProgress(appsOn("2026-12-14", "2026-12-15"), 0, now)
	if got.Goal != 0 || got.Met || got.Streak != 0 || got.Applied != 2 || got.Week != "2026-12-14" {
		t.Errorf("%+v", got)
	}
}

func TestGoalWeekBoundaries(t *testing.T) {
	// Sunday 2026-12-13 closes the week of 12-07; Monday 12-14 opens a new one.
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	got := buildGoalProgress(appsOn("2026-12-13", "2026-12-14"), 1, now)
	if got.Applied != 1 || !got.Met || got.Streak != 2 {
		t.Errorf("monday boundary: %+v", got)
	}
	sunday := time.Date(2026, 12, 20, 23, 59, 59, 0, time.UTC)
	got = buildGoalProgress(appsOn("2026-12-14", "2026-12-20", "2026-12-21"), 2, sunday)
	if got.Week != "2026-12-14" || got.Applied != 2 || !got.Met || got.Streak != 1 {
		t.Errorf("sunday boundary: %+v", got)
	}
}

func TestGoalInProgressWeekNeverBreaksStreak(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	// Goal 2: weeks of 11-30 and 12-07 met; this week has 1 so far.
	apps := appsOn("2026-11-30", "2026-12-02", "2026-12-07", "2026-12-09", "2026-12-15")
	got := buildGoalProgress(apps, 2, now)
	if got.Met || got.Applied != 1 || got.Streak != 2 {
		t.Errorf("in progress: %+v", got)
	}
	apps = append(apps, models.Application{ID: 9, DateApplied: strptr("2026-12-16")})
	got = buildGoalProgress(apps, 2, now)
	if !got.Met || got.Streak != 3 {
		t.Errorf("met this week: %+v", got)
	}
}

func TestGoalMissedWeekResetsQuietly(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	// Last week (12-07) missed; the week before met. Streak is 0, not negative, and not carried.
	got := buildGoalProgress(appsOn("2026-11-30", "2026-12-01", "2026-12-08"), 2, now)
	if got.Streak != 0 {
		t.Errorf("missed last week: %+v", got)
	}
	// A gap in the middle ends the run at the gap.
	apps := appsOn("2026-11-16", "2026-11-17", "2026-12-07", "2026-12-08", "2026-12-14", "2026-12-15")
	got = buildGoalProgress(apps, 2, now)
	if got.Streak != 2 || !got.Met {
		t.Errorf("gap: %+v", got)
	}
}

func TestGoalChangeReevaluatesHistory(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	apps := appsOn("2026-11-30", "2026-12-07", "2026-12-08", "2026-12-14")
	if got := buildGoalProgress(apps, 1, now); got.Streak != 3 {
		t.Errorf("goal 1: %+v", got)
	}
	if got := buildGoalProgress(apps, 2, now); got.Streak != 1 {
		t.Errorf("goal 2 (only last week met, this week in progress): %+v", got)
	}
}

func TestGoalIgnoresUndatedAndBadDates(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	apps := append(appsOn("not-a-date"), models.Application{ID: 5})
	got := buildGoalProgress(apps, 1, now)
	if got.Applied != 0 || got.Streak != 0 {
		t.Errorf("%+v", got)
	}
}

func TestGoalEndpointAndSetting(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	read := func() goalProgress {
		rec := doAuth(t, s, http.MethodGet, "/v1/applications/goal")
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		var g goalProgress
		if err := json.NewDecoder(rec.Body).Decode(&g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	if g := read(); g.Goal != 0 || g.Streak != 0 {
		t.Errorf("default should be off: %+v", g)
	}
	if err := s.putSetting(t.Context(), "goal.weekly_applications", 5); err != nil {
		t.Fatal(err)
	}
	if g := read(); g.Goal != 5 || g.Met {
		t.Errorf("after set: %+v", g)
	}
	if err := s.putSetting(t.Context(), "goal.weekly_applications", -1); err == nil {
		t.Error("negative goal accepted")
	}
	if err := s.putSetting(t.Context(), "goal.weekly_applications", 101); err == nil {
		t.Error("absurd goal accepted")
	}
}
