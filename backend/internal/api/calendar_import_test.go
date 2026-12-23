package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ics"
)

func inviteICS(uid, summary, start string, extra string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nSUMMARY:" + summary +
		"\r\nDTSTART:" + start + "\r\nDTEND:" + start[:9] + "18" + start[11:] + "\r\n" + extra + "END:VEVENT\r\nEND:VCALENDAR\r\n"
}

func TestGuessCompanyRole(t *testing.T) {
	cases := []struct {
		name string
		ev   ics.Event
		co   string
		role string
	}{
		{"with", ics.Event{Summary: "Interview with Acme Robotics"}, "Acme Robotics", ""},
		{"role at", ics.Event{Summary: "Senior Backend Engineer at Globex"}, "Globex", "Senior Backend Engineer"},
		{"google prefix", ics.Event{Summary: "Invitation: Phone screen with Initech @ Mon Jan 5, 2027 3pm (EST) (me@x.com)"}, "Initech", ""},
		{"company first", ics.Event{Summary: "Hooli - Staff Data Scientist"}, "Hooli", "Staff Data Scientist"},
		{"description kv", ics.Event{Summary: "Interview", Description: "Company: Umbrella Corp\nRole: QA Lead"}, "Umbrella Corp", "QA Lead"},
		{"organizer domain", ics.Event{Summary: "Technical interview", OrganizerEmail: "recruiter@mail.stark-industries.com"}, "Stark Industries", ""},
		{"zoom never company", ics.Event{Summary: "Zoom meeting", OrganizerEmail: "no-reply@zoom.us", URL: "https://us02web.zoom.us/j/123"}, "", ""},
		{"meet never company", ics.Event{Summary: "Call", URL: "https://meet.google.com/abc-defg-hij"}, "", ""},
		{"teams never company", ics.Event{Summary: "Interview with Microsoft Teams"}, "", ""},
		{"free mail", ics.Event{Summary: "Chat", OrganizerEmail: "someone@gmail.com"}, "", ""},
		{"for role", ics.Event{Summary: "Interview with Wayne Enterprises for the Product Designer role"}, "Wayne Enterprises", "Product Designer"},
	}
	for _, c := range cases {
		co, role := guessCompanyRole(c.ev)
		if co != c.co || role != c.role {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, co, role, c.co, c.role)
		}
	}
}

func icsPreview(t *testing.T, s *Server, text string) (int, map[string]any) {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/calendar/import/preview", map[string]any{"ics": text})
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestCalendarImportFlow(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if rec := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace"}); rec.Code != http.StatusOK {
		t.Fatalf("profile: %d", rec.Code)
	}
	// An existing application at Acme Robotics to match.
	csv := "Company,Position,Status\nAcme Robotics Inc,Backend Engineer,Applied\n"
	if rec := apiJSON(t, s, http.MethodPost, "/v1/applications/import", map[string]any{"csv": csv}); rec.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", rec.Code, rec.Body.String())
	}
	var apps []map[string]any
	rec := apiJSON(t, s, http.MethodGet, "/v1/applications", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &apps)
	appID := int64(apps[0]["id"].(float64))

	day := time.Now().AddDate(0, 0, 5).UTC().Format("20060102")
	file := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		strings.TrimSuffix(strings.TrimPrefix(inviteICS("uid-1@x", "Interview with Acme Robotics", day+"T150000Z", "LOCATION:Zoom\r\n"), "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n"), "END:VCALENDAR\r\n") +
		strings.TrimSuffix(strings.TrimPrefix(inviteICS("uid-2@x", "Onsite at Globex", day+"T160000Z", ""), "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n"), "END:VCALENDAR\r\n") +
		"END:VCALENDAR\r\n"

	code, prev := icsPreview(t, s, file)
	if code != http.StatusOK {
		t.Fatalf("preview: %d %v", code, prev)
	}
	rows := prev["events"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows: %v", rows)
	}
	r0 := rows[0].(map[string]any)
	if r0["guess_company"] != "Acme Robotics" || r0["match"] == nil || int64(r0["match"].(map[string]any)["application_id"].(float64)) != appID {
		t.Fatalf("row 0 should match the seeded application: %v", r0)
	}
	if rows[1].(map[string]any)["match"] != nil {
		t.Fatalf("Globex has no application: %v", rows[1])
	}

	apply := func(decisions []map[string]any) (int, map[string]any) {
		rec := apiJSON(t, s, http.MethodPost, "/v1/calendar/import/apply", map[string]any{"ics": file, "decisions": decisions})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	decisions := []map[string]any{
		{"uid": "uid-1@x", "action": "match", "application_id": appID},
		{"uid": "uid-2@x", "action": "create", "company": "Globex", "title": "Onsite loop"},
	}
	code, res := apply(decisions)
	if code != http.StatusOK || res["created_events"].(float64) != 2 || res["created_applications"].(float64) != 1 {
		t.Fatalf("apply: %d %v", code, res)
	}
	events := func() []map[string]any {
		var evs []map[string]any
		rec := apiJSON(t, s, http.MethodGet, "/v1/events", nil)
		_ = json.Unmarshal(rec.Body.Bytes(), &evs)
		return evs
	}
	if n := len(events()); n != 2 {
		t.Fatalf("want 2 calendar events, got %d", n)
	}

	// The matched application got a next step date and an activity entry.
	var log []map[string]any
	rec = apiJSON(t, s, http.MethodGet, "/v1/applications/"+itoa(int(appID))+"/events", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &log)
	kinds := ""
	for _, e := range log {
		kinds += e["kind"].(string) + ","
	}
	if !strings.Contains(kinds, "calendar") || !strings.Contains(kinds, "next_step") {
		t.Fatalf("activity log kinds: %s", kinds)
	}

	// Re-import with a changed title and time updates in place: still two events, none duplicated.
	file = strings.Replace(file, "Interview with Acme Robotics", "Final interview with Acme Robotics", 1)
	code, res = apply(decisions[:1])
	if code != http.StatusOK || res["updated_events"].(float64) != 1 || res["created_events"].(float64) != 0 {
		t.Fatalf("re-import: %d %v", code, res)
	}
	evs := events()
	if len(evs) != 2 {
		t.Fatalf("re-import duplicated: %d events", len(evs))
	}
	found := false
	for _, e := range evs {
		if strings.HasPrefix(e["title"].(string), "Final interview") {
			found = true
		}
	}
	if !found {
		t.Fatal("event title was not updated")
	}
	_, prev = icsPreview(t, s, file)
	if prev["events"].([]any)[0].(map[string]any)["already_imported"] != true {
		t.Fatal("preview should flag an already imported UID")
	}

	// Skip writes nothing; a cancelled re-import removes the event.
	if code, res = apply([]map[string]any{{"uid": "uid-2@x", "action": "skip"}}); code != http.StatusOK || res["skipped"].(float64) != 1 {
		t.Fatalf("skip: %d %v", code, res)
	}
	file = strings.Replace(file, "UID:uid-1@x\r\n", "UID:uid-1@x\r\nSTATUS:CANCELLED\r\n", 1)
	if code, res = apply(decisions[:1]); code != http.StatusOK || res["removed_events"].(float64) != 1 {
		t.Fatalf("cancel: %d %v", code, res)
	}
	if n := len(events()); n != 1 {
		t.Fatalf("want 1 event after cancel, got %d", n)
	}
}

func TestCalendarImportRejectsBadInput(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	if code, _ := icsPreview(t, s, "not a calendar"); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Fatalf("garbage should be a validation error, got %d", code)
	}
	if code, _ := icsPreview(t, s, ""); code == http.StatusOK {
		t.Fatal("empty should fail")
	}
	file := inviteICS("u", "Interview with Acme", "20270105T150000Z", "")
	for name, d := range map[string]map[string]any{
		"unknown action": {"uid": "u", "action": "explode"},
		"unknown uid":    {"uid": "nope", "action": "create", "company": "A", "title": "B"},
		"missing app":    {"uid": "u", "action": "match", "application_id": 9999},
		"blank company":  {"uid": "u", "action": "create", "company": " ", "title": "B"},
	} {
		rec := apiJSON(t, s, http.MethodPost, "/v1/calendar/import/apply", map[string]any{"ics": file, "decisions": []any{d}})
		if rec.Code == http.StatusOK {
			t.Errorf("%s: expected an error, got 200", name)
		}
	}
	// Create with no profile is a clear conflict, and nothing is written.
	rec := apiJSON(t, s, http.MethodPost, "/v1/calendar/import/apply", map[string]any{"ics": file,
		"decisions": []any{map[string]any{"uid": "u", "action": "create", "company": "Acme", "title": "Eng"}}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("no profile: %d %s", rec.Code, rec.Body.String())
	}
}
