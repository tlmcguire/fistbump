package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

type achievementRow struct {
	ID       string  `json:"id"`
	EarnedAt *string `json:"earned_at"`
	Progress *struct {
		Current, Target int
		Unit            string
	} `json:"progress"`
}

func getAchievements(t *testing.T, s *Server) map[string]achievementRow {
	t.Helper()
	rec := apiJSON(t, s, http.MethodGet, "/v1/achievements", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("achievements: %d %s", rec.Code, rec.Body.String())
	}
	var rows []achievementRow
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]achievementRow{}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out
}

func TestAchievementsFollowTheData(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	empty := getAchievements(t, s)
	if len(empty) < 10 {
		t.Fatalf("expected the catalog, got %d rows", len(empty))
	}
	for id, a := range empty {
		if a.EarnedAt != nil {
			t.Errorf("%s earned on an empty database", id)
		}
	}

	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada", "skills": []string{"go"}}); rec.Code != http.StatusOK {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body.String())
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": "Acme", "position_title": "Engineer", "source": "pasted", "raw_text": "Required: Go",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body.String())
	}
	var job struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Saved"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("app: %d %s", rec.Code, rec.Body.String())
	}
	var app struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &app)

	if got := getAchievements(t, s); got["first_application"].EarnedAt != nil {
		t.Error("a Saved application is not a sent one")
	}
	for _, status := range []string{"Applied", "Interviewing", "Offered"} {
		if rec := apiJSON(t, s, http.MethodPut, "/v1/applications/"+itoa(int(app.ID)), map[string]any{"status": status}); rec.Code != http.StatusOK {
			t.Fatalf("move to %s: %d %s", status, rec.Code, rec.Body.String())
		}
	}
	got := getAchievements(t, s)
	for _, id := range []string{"first_application", "first_interview", "first_offer"} {
		if got[id].EarnedAt == nil {
			t.Errorf("%s should be earned", id)
		}
	}
	if p := got["applications_10"].Progress; p == nil || p.Current != 1 || p.Target != 10 || p.Unit != "applications" {
		t.Errorf("applications_10 progress = %+v", p)
	}
	// reading is read-only and stable
	again := getAchievements(t, s)
	if *again["first_offer"].EarnedAt != *got["first_offer"].EarnedAt {
		t.Error("earned_at changed between reads")
	}
}
