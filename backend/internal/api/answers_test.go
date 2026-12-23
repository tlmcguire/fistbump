package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Item 54: answers are versioned, matched against draft questions, and exported.
func TestAnswersLibrary(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/answers", map[string]any{
		"question": "Do you need visa sponsorship?", "tags": []string{"visa", "work authorization"}, "body": "No, I am a citizen."})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var a struct {
		ID      int64 `json:"id"`
		Version int   `json:"version"`
	}
	json.Unmarshal(rec.Body.Bytes(), &a)
	if a.Version != 1 {
		t.Fatalf("version %d", a.Version)
	}
	for _, bad := range []map[string]any{{"question": "", "body": "x"}, {"question": "q", "body": " "}} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/answers", bad); rec.Code != 422 {
			t.Errorf("invalid accepted: %d", rec.Code)
		}
	}
	id := strconv.FormatInt(a.ID, 10)

	// editing the wording adds a version and keeps the old one; editing only the tags does not
	rec = apiJSON(t, s, http.MethodPut, "/v1/answers/"+id, map[string]any{"question": "Do you need visa sponsorship?", "tags": []string{"visa"}, "body": "No. I am a US citizen."})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":2`) || !strings.Contains(rec.Body.String(), "No, I am a citizen.") {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPut, "/v1/answers/"+id, map[string]any{"question": "Do you need visa sponsorship?", "tags": []string{"visa", "legal"}, "body": "No. I am a US citizen."})
	if !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Errorf("tag-only edit made a version: %s", rec.Body)
	}

	// matching: a reworded question finds it, an unrelated one does not
	match := func(q string) string {
		return apiJSON(t, s, http.MethodGet, "/v1/answers/match?q="+strings.ReplaceAll(q, " ", "%20"), nil).Body.String()
	}
	if got := match("Will you require visa sponsorship now or in the future?"); !strings.Contains(got, "citizen") {
		t.Errorf("no match: %s", got)
	}
	if got := match("What is your favourite colour?"); got != "[]\n" && got != "[]" {
		t.Errorf("unrelated matched: %s", got)
	}

	// a Q&A draft takes its text from a strong match
	job := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": "Engineer", "source": "pasted", "raw_text": "Go"})
	var j struct{ ID int64 }
	json.Unmarshal(job.Body.Bytes(), &j)
	rec = apiJSON(t, s, http.MethodPost, "/v1/jobs/"+strconv.FormatInt(j.ID, 10)+"/drafts", map[string]any{"kind": "qa", "prompt": "Do you need visa sponsorship?", "generate": true})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "US citizen") || !strings.Contains(rec.Body.String(), `"engine":"answers"`) {
		t.Fatalf("draft from answer: %d %s", rec.Code, rec.Body)
	}

	// the backup carries answers and every version
	if body := apiJSON(t, s, http.MethodGet, "/v1/export/full", nil).Body.String(); !strings.Contains(body, `"answer_versions"`) || !strings.Contains(body, "No, I am a citizen.") {
		t.Errorf("export lacks answers")
	}

	if rec := apiJSON(t, s, http.MethodDelete, "/v1/answers/"+id, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/answers/"+id, nil); rec.Code != 404 {
		t.Errorf("after delete: %d", rec.Code)
	}
}
