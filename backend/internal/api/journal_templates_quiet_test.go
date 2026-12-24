package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Items 129, 108 and 109: journal entries, pipeline templates and the quiet watchdog.

func mkJobApp(t *testing.T, s *Server, company, title string) (jobID, appID int64) {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Okafor", "email": "ada@example.com"})
	if rec.Code >= 300 {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": company, "position_title": title, "source": "pasted", "raw_text": "Required: Go, SQL"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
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

func mkEvent(t *testing.T, s *Server, jobID int64, kind string) int64 {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/events", map[string]any{"job_id": jobID, "kind": kind, "title": "Panel",
		"starts_at": "2026-12-01T10:00:00Z", "ends_at": "2026-12-01T11:00:00Z"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("event: %d %s", rec.Code, rec.Body)
	}
	var e struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &e)
	return e.ID
}

func TestJournalLifecycleAndPrepPack(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	jobA, appA := mkJobApp(t, s, "Acme", "Backend Engineer")
	jobB, _ := mkJobApp(t, s, "Acme", "Platform Engineer")
	ev := mkEvent(t, s, jobA, "interview")
	base := "/v1/applications/" + strconv.FormatInt(appA, 10) + "/journal"

	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "outcome": "moved_on"}); rec.Code != 422 {
		t.Errorf("bad outcome: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": mkEvent(t, s, jobB, "interview"), "outcome": "advanced", "lessons": "x"}); rec.Code != 422 {
		t.Errorf("other job's interview: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "outcome": "advanced"}); rec.Code != 422 {
		t.Errorf("empty entry: %d", rec.Code)
	}
	rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "outcome": "advanced", "feedback": "Panel liked the design", "lessons": "Prepare a STAR story for trade-offs"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var entry struct {
		ID         int64  `json:"id"`
		EventTitle string `json:"event_title"`
	}
	json.Unmarshal(rec.Body.Bytes(), &entry)
	if entry.EventTitle != "Panel" {
		t.Errorf("event title not copied: %q", entry.EventTitle)
	}
	// several entries per interview are allowed, unlike reflections
	if rec := apiJSON(t, s, http.MethodPost, base, map[string]any{"event_id": ev, "outcome": "rejected", "feedback": "No second round"}); rec.Code != http.StatusCreated {
		t.Errorf("second entry: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, base, nil); !strings.Contains(rec.Body.String(), "STAR story") {
		t.Errorf("list: %s", rec.Body)
	}
	// prep pack for another job at the same company carries the lessons
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(jobB, 10)+"/drafts", map[string]any{"kind": "interview_prep", "generate": true})
	if rec.Code != http.StatusCreated {
		t.Fatalf("prep: %d %s", rec.Code, rec.Body)
	}
	var draft struct{ Content string }
	json.Unmarshal(rec.Body.Bytes(), &draft)
	if !strings.Contains(draft.Content, "Lessons From Past Interviews") || !strings.Contains(draft.Content, "Lesson: Prepare a STAR story for trade-offs") {
		t.Errorf("prep pack missing journal lessons:\n%s", draft.Content)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/journal/"+strconv.FormatInt(entry.ID, 10), map[string]any{"outcome": "rejected", "feedback": "Updated"}); rec.Code != 200 {
		t.Errorf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/journal/"+strconv.FormatInt(entry.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
}

func TestPipelineTemplatesApply(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	_, _ = mkJobApp(t, s, "Acme", "Backend Engineer")
	// refused: empty stages, unknown stage, duplicate stage
	if rec := apiJSON(t, s, http.MethodPost, "/v1/pipeline-templates", map[string]any{"name": "X", "stages": []string{}}); rec.Code != 422 {
		t.Errorf("empty stages: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/pipeline-templates", map[string]any{"name": "X", "stages": []string{"Saved", "Woo"}}); rec.Code != 422 {
		t.Errorf("unknown stage: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/pipeline-templates", map[string]any{"name": "X", "stages": []string{"Saved", "Saved"}}); rec.Code != 422 {
		t.Errorf("duplicate stage: %d", rec.Code)
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/pipeline-templates", map[string]any{"name": "Contract", "job_type": "contract", "stages": []string{"Saved", "Interviewing", "Offered"}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var tmpl struct {
		ID     int64    `json:"id"`
		Stages []string `json:"stages"`
	}
	json.Unmarshal(rec.Body.Bytes(), &tmpl)
	if len(tmpl.Stages) != 3 {
		t.Errorf("stages: %v", tmpl.Stages)
	}
	// apply needs an untracked job: the first job already has an application
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Gamma", "position_title": "Dev", "source": "pasted", "raw_text": "Go"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
	var untracked struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &untracked)
	rec = apiJSON(t, s, http.MethodPost, "/v1/pipeline-templates/"+strconv.FormatInt(tmpl.ID, 10)+"/apply", map[string]any{"job_id": untracked.ID})
	if rec.Code != http.StatusCreated {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body)
	}
	var app struct {
		Status             string `json:"status"`
		PipelineTemplateID int64  `json:"pipeline_template_id"`
	}
	json.Unmarshal(rec.Body.Bytes(), &app)
	if app.Status != "Saved" || app.PipelineTemplateID != tmpl.ID {
		t.Errorf("applied app: %+v", app)
	}
	// default sequence unchanged: a plain application has no template
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Beta", "position_title": "Dev", "source": "pasted", "raw_text": "Go"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
	var job2 struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &job2)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job2.ID, "status": "Saved"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("plain app: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "pipeline_template_id") {
		t.Errorf("plain app should have no template: %s", rec.Body)
	}
	// update, list, delete
	if rec := apiJSON(t, s, http.MethodPut, "/v1/pipeline-templates/"+strconv.FormatInt(tmpl.ID, 10), map[string]any{"name": "Contract v2", "stages": []string{"Applied", "Offered"}}); rec.Code != 200 {
		t.Errorf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/pipeline-templates", nil); !strings.Contains(rec.Body.String(), "Contract v2") {
		t.Errorf("list: %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/pipeline-templates/"+strconv.FormatInt(tmpl.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
}

func TestWatchlistQuiet(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	jobID, _ := mkJobApp(t, s, "Acme", "Backend Engineer")
	// watch two boards: one with a fresh posting, one never seen
	if rec := apiJSON(t, s, http.MethodPut, "/v1/settings", map[string]any{"connectors.custom_boards": []string{"greenhouse:acme", "greenhouse:ghost"}}); rec.Code >= 300 {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body)
	}
	// point the job at the acme board, seen long ago
	if _, err := s.db.Exec(`UPDATE jobs SET board = 'acme', searched_at = '2026-10-01T00:00:00Z' WHERE id = ?`, jobID); err != nil {
		t.Fatal(err)
	}
	rec := apiJSON(t, s, http.MethodGet, "/v1/watchlist/quiet?now=2026-12-24T00:00:00Z", nil)
	if rec.Code != 200 {
		t.Fatalf("quiet: %d %s", rec.Code, rec.Body)
	}
	var list []struct {
		Board         string  `json:"board"`
		Quiet         bool    `json:"quiet"`
		QuietDays     *int    `json:"quiet_days"`
		LastPostingAt *string `json:"last_posting_at"`
	}
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list) != 2 {
		t.Fatalf("entries: %+v", list)
	}
	if !list[0].Quiet || list[0].QuietDays == nil || *list[0].QuietDays != 84 {
		t.Errorf("acme should be quiet 84 days: %+v", list[0])
	}
	if !list[1].Quiet || list[1].LastPostingAt != nil {
		t.Errorf("ghost should be quiet with no posting: %+v", list[1])
	}
	// a 100-day threshold makes acme not quiet
	rec = apiJSON(t, s, http.MethodGet, "/v1/watchlist/quiet?now=2026-12-24T00:00:00Z&days=100", nil)
	json.Unmarshal(rec.Body.Bytes(), &list)
	if list[0].Quiet {
		t.Errorf("acme should not be quiet at 100 days: %+v", list[0])
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/watchlist/quiet?days=0", nil); rec.Code != 422 {
		t.Errorf("days=0: %d", rec.Code)
	}
}
