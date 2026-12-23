package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Item 49: a reflection belongs to one application and one interview, and its notes reach the prep pack
// for the next interview at that company.
func TestReflectionsLifecycleAndPrepPack(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Okafor", "email": "ada@example.com"}); rec.Code >= 300 {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body)
	}
	mk := func(title string) (jobID, appID int64) {
		rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": title, "source": "pasted", "raw_text": "Required: Go, SQL"})
		var job struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &job)
		rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Interviewing"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("application: %d %s", rec.Code, rec.Body)
		}
		var app struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &app)
		return job.ID, app.ID
	}
	jobA, appA := mk("Backend Engineer")
	jobB, _ := mk("Platform Engineer")

	event := func(job int64, kind string) int64 {
		rec := apiJSON(t, s, http.MethodPost, "/v1/events", map[string]any{"job_id": job, "kind": kind, "title": "Panel",
			"starts_at": "2026-12-01T10:00:00Z", "ends_at": "2026-12-01T11:00:00Z"})
		if rec.Code != http.StatusCreated {
			t.Fatalf("event: %d %s", rec.Code, rec.Body)
		}
		var e struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &e)
		return e.ID
	}
	ev := event(jobA, "interview")
	base := "/v1/applications/" + strconv.FormatInt(appA, 10) + "/reflections"

	// refused: another job's interview, a non-interview event, an empty note, a bad rating
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": event(jobB, "interview"), "rating": 3}); rec.Code != 422 {
		t.Errorf("other job's interview: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": event(jobA, "call"), "rating": 3}); rec.Code != 422 {
		t.Errorf("call event: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev}); rec.Code != 422 {
		t.Errorf("empty reflection: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "rating": 9}); rec.Code != 422 {
		t.Errorf("rating 9: %d", rec.Code)
	}

	rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "rating": 4, "asked": "Design a rate limiter", "how_it_went": "Solid", "study": "Token bucket vs leaky bucket"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var ref struct {
		ID         int64  `json:"id"`
		EventTitle string `json:"event_title"`
	}
	json.Unmarshal(rec.Body.Bytes(), &ref)
	if ref.EventTitle != "Panel" {
		t.Errorf("event title not copied: %q", ref.EventTitle)
	}
	// exactly one per interview
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "rating": 2}); rec.Code != http.StatusConflict {
		t.Errorf("second reflection for one interview: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodGet, base, nil); !strings.Contains(rec.Body.String(), "Token bucket") {
		t.Errorf("list: %s", rec.Body)
	}

	// the prep pack for another job at the same company carries the note
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(jobB, 10)+"/drafts", map[string]any{"kind": "interview_prep", "generate": true})
	if rec.Code != http.StatusCreated {
		t.Fatalf("prep: %d %s", rec.Code, rec.Body)
	}
	var draft struct{ Content string }
	json.Unmarshal(rec.Body.Bytes(), &draft)
	if !strings.Contains(draft.Content, "Your Notes From Past Interviews") || !strings.Contains(draft.Content, "To study: Token bucket vs leaky bucket") {
		t.Errorf("prep pack missing reflection:\n%s", draft.Content)
	}

	// update and delete
	if rec := apiJSON(t, s, http.MethodPut, "/v1/reflections/"+strconv.FormatInt(ref.ID, 10), map[string]any{"rating": 5, "how_it_went": "Better on reflection"}); rec.Code != 200 {
		t.Errorf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/reflections/"+strconv.FormatInt(ref.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(jobB, 10)+"/drafts", map[string]any{"kind": "interview_prep", "generate": true})
	json.Unmarshal(rec.Body.Bytes(), &draft)
	if strings.Contains(draft.Content, "Past Interviews") {
		t.Errorf("deleted reflection still in the pack")
	}
}
