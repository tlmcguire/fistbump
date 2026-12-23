package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

const interviewEmail = "From: Sam Lee <sam@acme.example>\r\nSubject: Interview invitation - Backend Engineer\r\nContent-Type: text/plain\r\n\r\nHi Ada,\r\n\r\nThanks for applying to Acme. We\u2019d like to schedule an interview with you next week.\r\n"

func TestClassifyStageEmail(t *testing.T) {
	cases := []struct {
		name, subject, body, signal, status string
		review                              bool
	}{
		{"interview", "Interview invitation", "We'd like to schedule an interview with you.", "interview", "Interviewing", false},
		{"rejection", "Your application", "Unfortunately we are not moving forward with your application.", "rejection", "Rejected", false},
		{"offer", "Offer", "We are pleased to offer you the role. Offer letter attached.", "offer", "Offered", false},
		{"negated offer", "Update", "We are unable to offer you the position.", "unclear", "", true},
		{"mixed", "Update", "Unfortunately, the position has been filled, but we would like to schedule a call about other roles.", "mixed", "", true},
		{"acknowledgement", "Thanks", "We received your application and it is under review.", "update", "", false},
		{"nothing", "Hello", "Just saying hi.", "unclear", "", true},
	}
	for _, c := range cases {
		signal, status, evidence, review := classifyStageEmail(c.subject, c.body)
		if signal != c.signal || status != c.status || review != c.review {
			t.Errorf("%s: got %s/%s/%v, want %s/%s/%v", c.name, signal, status, review, c.signal, c.status, c.review)
		}
		if c.status != "" && len(evidence) == 0 {
			t.Errorf("%s: a proposed move must carry its evidence", c.name)
		}
	}
}

// The suggestion route only reads; accepting it moves the stage and logs the evidence.
func TestEmailStageSuggestAndAccept(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Okafor"})
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": "Backend Engineer", "source": "pasted", "raw_text": "Go"})
	var job struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &job)
	rec = apiJSON(t, s, http.MethodPost, "/v1/applications", map[string]any{"job_id": job.ID, "status": "Applied"})
	var app struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &app)
	appURL := "/v1/applications/" + strconv.FormatInt(app.ID, 10)

	rec = apiJSON(t, s, http.MethodPost, "/v1/applications/email-suggestion", map[string]any{"email": interviewEmail})
	if rec.Code != http.StatusOK {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body)
	}
	var sug struct {
		Status      string   `json:"status"`
		NeedsReview bool     `json:"needs_review"`
		Evidence    []string `json:"evidence"`
		Candidates  []struct {
			ApplicationID int64 `json:"application_id"`
		} `json:"candidates"`
	}
	json.Unmarshal(rec.Body.Bytes(), &sug)
	if sug.Status != "Interviewing" || sug.NeedsReview || len(sug.Evidence) == 0 || len(sug.Candidates) != 1 || sug.Candidates[0].ApplicationID != app.ID {
		t.Fatalf("suggestion = %s", rec.Body)
	}

	// reading never changes the application
	rec = apiJSON(t, s, http.MethodGet, appURL, nil)
	if !strings.Contains(rec.Body.String(), `"status":"Applied"`) {
		t.Fatalf("the suggestion changed the stage: %s", rec.Body)
	}

	// an unknown stage is refused; accepting moves it and logs the evidence
	if rec := apiJSON(t, s, http.MethodPost, appURL+"/email-stage", map[string]any{"status": "Nope"}); rec.Code != 422 {
		t.Errorf("bad status: %d", rec.Code)
	}
	rec = apiJSON(t, s, http.MethodPost, appURL+"/email-stage", map[string]any{"status": "Interviewing", "evidence": sug.Evidence, "subject": "Interview invitation"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"Interviewing"`) {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, appURL+"/events", nil)
	log := rec.Body.String()
	if !strings.Contains(log, "Applied → Interviewing") || !strings.Contains(log, "email_suggestion") || !strings.Contains(log, "schedule an interview") {
		t.Errorf("activity log = %s", log)
	}
}
