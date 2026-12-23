package api

import (
	"fmt"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func appPath(id int64) string { return fmt.Sprintf("/v1/applications/%d", id) }

func TestRejectionReasonValidationAndRoundTrip(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	id := trackJob(t, s, trackableJob(t, s))

	// Not Rejected yet: a reason is a 422, and so is a note.
	expectField(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":"compensation"}`), "rejection_reason")
	expectField(t, call(t, s, "PUT", appPath(id), `{"rejection_note":"too low"}`), "rejection_note")
	// Explicit nulls are harmless.
	expect(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":null,"rejection_note":null}`), 200)

	out := expect(t, call(t, s, "PUT", appPath(id), `{"status":"Rejected"}`), 200)
	if out["rejection_reason"] != nil || out["rejection_note"] != nil {
		t.Errorf("a fresh rejection has no reason, got %v", out)
	}
	expectField(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":"bad_taste"}`), "rejection_reason")
	expectField(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":7}`), "rejection_reason")
	long := make([]byte, 1001)
	for i := range long {
		long[i] = 'x'
	}
	expectField(t, call(t, s, "PUT", appPath(id), fmt.Sprintf(`{"rejection_note":%q}`, string(long))), "rejection_note")

	out = expect(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":"compensation","rejection_note":"  Offered band was 20% under  "}`), 200)
	if out["rejection_reason"] != "compensation" || out["rejection_note"] != "Offered band was 20% under" {
		t.Errorf("saved = %v", out)
	}
	got := expect(t, call(t, s, "GET", appPath(id), ""), 200)
	if got["rejection_reason"] != "compensation" {
		t.Errorf("GET = %v", got)
	}
	if list := listApplications(t, s, ""); list[0]["rejection_reason"] != "compensation" {
		t.Errorf("list = %v", list[0])
	}
	// A blank note clears the note only.
	out = expect(t, call(t, s, "PUT", appPath(id), `{"rejection_note":"   "}`), 200)
	if out["rejection_note"] != nil || out["rejection_reason"] != "compensation" {
		t.Errorf("blank note = %v", out)
	}
}

func eventDetails(t *testing.T, s *Server, id int64, kind string) []string {
	t.Helper()
	evs, err := s.store.ListApplicationEvents(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range evs {
		if e.Kind == kind {
			out = append(out, e.Detail)
		}
	}
	return out
}

func TestRejectionReasonClearedWhenStatusMovesAway(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	id := trackJob(t, s, trackableJob(t, s))
	expect(t, call(t, s, "PUT", appPath(id), `{"status":"Rejected","rejection_reason":"location_or_work_mode","rejection_note":"onsite only"}`), 200)

	// A client writing the whole row back while it leaves Rejected is not an error; the values drop.
	out := expect(t, call(t, s, "PUT", appPath(id), `{"status":"Applied","rejection_reason":"location_or_work_mode"}`), 200)
	if out["rejection_reason"] != nil || out["rejection_note"] != nil {
		t.Errorf("after leaving Rejected = %v, want both cleared", out)
	}
	got := eventDetails(t, s, id, "rejection_reason")
	if len(got) != 2 || got[0] != "location_or_work_mode" || got[1] != "(cleared)" {
		t.Errorf("log = %v, want the reason then (cleared)", got)
	}
	// And the note text never lands in the log.
	for _, d := range eventDetails(t, s, id, "rejection_reason") {
		if d == "onsite only" {
			t.Error("the note text leaked into the activity log")
		}
	}
	expectField(t, call(t, s, "PUT", appPath(id), `{"rejection_reason":"other"}`), "rejection_reason")
}

func TestBulkStatusClearsRejectionReason(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	id := trackJob(t, s, trackableJob(t, s))
	expect(t, call(t, s, "PUT", appPath(id), `{"status":"Rejected","rejection_reason":"withdrew"}`), 200)
	// Rejected to Rejected keeps it.
	call(t, s, "POST", "/v1/applications/bulk-status", fmt.Sprintf(`{"ids":[%d],"status":"Rejected"}`, id))
	if got := expect(t, call(t, s, "GET", appPath(id), ""), 200); got["rejection_reason"] != "withdrew" {
		t.Errorf("kept = %v", got)
	}
	call(t, s, "POST", "/v1/applications/bulk-status", fmt.Sprintf(`{"ids":[%d],"status":"Interviewing"}`, id))
	got := expect(t, call(t, s, "GET", appPath(id), ""), 200)
	if got["rejection_reason"] != nil {
		t.Errorf("after bulk move = %v, want cleared", got)
	}
	if d := eventDetails(t, s, id, "rejection_reason"); len(d) != 2 || d[1] != "(cleared)" {
		t.Errorf("log = %v", d)
	}
}

func TestStatsByRejectionReason(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	expect(t, call(t, s, "PUT", "/v1/resume/profile", `{"full_name":"Ada Lovelace"}`), 200)
	mk := func(i int) int64 {
		out := expect(t, call(t, s, "POST", "/v1/jobs", fmt.Sprintf(`{"raw_text":"Analyst %d at Acme\nSQL"}`, i)), 201)
		return trackJob(t, s, int64(out["id"].(float64)))
	}
	put := func(id int64, body string) { expect(t, call(t, s, "PUT", appPath(id), body), 200) }

	a, b, c, d, e := mk(1), mk(2), mk(3), mk(4), mk(5)
	put(a, `{"status":"Applied"}`)
	put(a, `{"status":"Rejected","rejection_reason":"no_response"}`) // after applying
	put(b, `{"status":"Applied"}`)
	put(b, `{"status":"Interviewing"}`)
	put(b, `{"status":"Rejected","rejection_reason":"no_response"}`) // after interview
	put(c, `{"status":"Applied"}`)
	put(c, `{"status":"Offered"}`)
	put(c, `{"status":"Rejected","rejection_reason":"compensation"}`) // after offer
	put(d, `{"status":"Rejected"}`)                                   // never applied, no reason: unknown / unknown
	put(e, `{"status":"Applied"}`)                                    // still open: not counted

	out := expect(t, call(t, s, "GET", "/v1/applications/stats", ""), 200)
	by := out["by_rejection_reason"].(map[string]any)
	if by["total"] != float64(4) {
		t.Fatalf("total = %v, want 4", by["total"])
	}
	reasons := by["reasons"].([]any)
	want := []struct {
		id    string
		count float64
	}{{"no_response", 2}, {"compensation", 1}, {"unknown", 1}}
	if len(reasons) != len(want) {
		t.Fatalf("reasons = %v", reasons)
	}
	for i, w := range want {
		r := reasons[i].(map[string]any)
		if r["reason"] != w.id || r["count"] != w.count {
			t.Errorf("reasons[%d] = %v, want %s x%v", i, r, w.id, w.count)
		}
	}
	if sh := reasons[0].(map[string]any)["share"]; sh != 0.5 {
		t.Errorf("share = %v, want 0.5", sh)
	}
	stages := map[string]float64{}
	for _, st := range by["stopped_after"].([]any) {
		m := st.(map[string]any)
		stages[m["stage"].(string)] = m["count"].(float64)
	}
	if stages["after_applying"] != 1 || stages["after_interview"] != 1 || stages["after_offer"] != 1 || stages["unknown"] != 1 {
		t.Errorf("stopped_after = %v", stages)
	}
}

func TestStatsByRejectionReasonEmpty(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	out := expect(t, call(t, s, "GET", "/v1/applications/stats", ""), 200)
	by := out["by_rejection_reason"].(map[string]any)
	if by["total"] != float64(0) || len(by["reasons"].([]any)) != 0 || len(by["stopped_after"].([]any)) != 4 {
		t.Errorf("empty = %v", by)
	}
}

func TestStageReachedBeforeRejection(t *testing.T) {
	ev := func(kind, detail string) models.ApplicationEvent {
		return models.ApplicationEvent{Kind: kind, Detail: detail}
	}
	cases := map[string][]models.ApplicationEvent{
		stoppedUnknown:        nil,
		"unknown-import":      {ev("created", "Rejected")},
		stoppedAfterApplying:  {ev("created", "Saved"), ev("status", "Saved → Applied"), ev("status", "Applied → Rejected")},
		stoppedAfterInterview: {ev("created", "Saved"), ev("status", "moved to Applied"), ev("status", "moved to Interviewing"), ev("status", "moved to Rejected")},
		stoppedAfterOffer:     {ev("created", "Applied"), ev("status", "Applied → Offered"), ev("status", "Offered → Rejected")},
	}
	for name, events := range cases {
		want := name
		if name == "unknown-import" {
			want = stoppedUnknown
		}
		if got := stageReachedBeforeRejection(events); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
	// Rejected, reopened to Applied, rejected again: the interview it once had still counts.
	again := []models.ApplicationEvent{ev("created", "Saved"), ev("status", "Saved → Interviewing"), ev("status", "Interviewing → Rejected"),
		ev("status", "Rejected → Applied"), ev("status", "Applied → Rejected")}
	if got := stageReachedBeforeRejection(again); got != stoppedAfterInterview {
		t.Errorf("reopened = %s", got)
	}
}
