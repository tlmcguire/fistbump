package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
)

// Item 16: the queue endpoint enqueues one round per job, skips jobs that already
// have a live round, and never stacks a repeat inside one request.
func TestRevisionQueueDedupesLiveJobs(t *testing.T) {
	// The blocker engine holds every round open, so the jobs stay live while the test
	// re-queues them.
	s := newRoundServer(t, ai.Engines{Local: newBlocker()})
	first := seedRound(t, s) // profile + one job
	second := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Data Engineer at Acme\nSQL"}`), 201)
	third := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Data Architect at Acme\nSQL"}`), 201)
	body := fmt.Sprintf(`{"job_ids":[%s,%d,%d],"engine":"local"}`, first, int64(second["id"].(float64)), int64(third["id"].(float64)))

	out := expect(t, call(t, s, "POST", "/v1/revisions/queue", body), http.StatusAccepted)
	queued := out["queued"].([]any)
	if len(queued) != 3 || len(out["skipped"].([]any)) != 0 {
		t.Fatalf("queue = %v", out)
	}
	allQueued := []string{}
	for _, q := range queued {
		rev := q.(map[string]any)
		if rev["source"] != "manual" || rev["status"] != "queued" {
			t.Fatalf("queued round is not a manual queued round: %v", rev)
		}
		allQueued = append(allQueued, fmt.Sprint(rev["id"]))
	}

	// A repeat while the rounds are live queues nothing: every job is skipped.
	out = expect(t, call(t, s, "POST", "/v1/revisions/queue", body), http.StatusAccepted)
	if len(out["queued"].([]any)) != 0 || len(out["skipped"].([]any)) != 3 {
		t.Fatalf("re-queue of live jobs = %v", out)
	}

	// A duplicate inside one request enqueues once: a job not queued yet, named twice.
	fourth := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Data Analyst at Acme\nSQL"}`), 201)
	out = expect(t, call(t, s, "POST", "/v1/revisions/queue",
		fmt.Sprintf(`{"job_ids":[%d,%d],"engine":"local"}`, int64(fourth["id"].(float64)), int64(fourth["id"].(float64)))), http.StatusAccepted)
	if len(out["queued"].([]any)) != 1 || len(out["skipped"].([]any)) != 1 {
		t.Fatalf("duplicate inside one request = %v", out)
	}
	allQueued = append(allQueued, fmt.Sprint(out["queued"].([]any)[0].(map[string]any)["id"]))

	// An unknown job is skipped, not an error.
	out = expect(t, call(t, s, "POST", "/v1/revisions/queue", `{"job_ids":[99999],"engine":"local"}`), http.StatusAccepted)
	if len(out["queued"].([]any)) != 0 || len(out["skipped"].([]any)) != 1 {
		t.Fatalf("unknown job = %v", out)
	}

	// Cancel the held rounds so the test ends clean.
	for _, id := range allQueued {
		expect(t, call(t, s, "POST", "/v1/revisions/"+id+"/cancel", ""), http.StatusOK)
	}
}

func TestRevisionQueueValidation(t *testing.T) {
	s := newRoundServer(t, ai.Engines{Rules: ai.Rules{}})
	if rec := call(t, s, "POST", "/v1/revisions/queue", `{"job_ids":[]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty queue = %d", rec.Code)
	}
	if rec := call(t, s, "POST", "/v1/revisions/queue", `{"job_ids":[1],"engine":"magic"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown engine = %d", rec.Code)
	}
}

// Item 16: the scheduler hook queues tailoring for intake jobs only when the setting
// is on, only above the fit threshold, and labels the rounds "auto". The cap keeps a
// low threshold from flooding the queue. Nothing is ever accepted: suggestions stay
// pending for the user.
func TestAutoTailorHookGating(t *testing.T) {
	s := newRoundServer(t, ai.Engines{Rules: ai.Rules{}})
	ctx := context.Background()
	seedRound(t, s)
	job := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Data Analyst at Acme\nSQL"}`), 201)
	jobID := fmt.Sprint(job["id"])
	list := func() []map[string]any {
		return expect2(t, call(t, s, "GET", "/v1/revisions?job_id="+jobID, ""))
	}

	// Off (the default): nothing is queued.
	if n := s.autoTailorIntake(ctx, []intakeJob{{id: int64(job["id"].(float64)), fit: 90}}); n != 0 {
		t.Fatalf("auto-tailor is off but %d rounds queued", n)
	}
	if revs := list(); len(revs) != 0 {
		t.Fatalf("rounds queued while the setting is off: %v", revs)
	}

	// On with a threshold: below it, nothing; at or above it, one round labeled auto.
	expect(t, call(t, s, "PUT", "/v1/settings",
		`{"automation.auto_tailor":"on","automation.auto_tailor_min_fit":70,"automation.auto_tailor_engine":"rules"}`), http.StatusOK)
	if n := s.autoTailorIntake(ctx, []intakeJob{{id: int64(job["id"].(float64)), fit: 69}}); n != 0 {
		t.Fatalf("a job below the threshold queued %d rounds", n)
	}
	if n := s.autoTailorIntake(ctx, []intakeJob{{id: int64(job["id"].(float64)), fit: 90}}); n != 1 {
		t.Fatalf("a job at the threshold queued %d rounds", n)
	}
	revs := list()
	if len(revs) != 1 {
		t.Fatalf("auto round missing: %v", revs)
	}
	id := fmt.Sprint(revs[0]["id"])
	rev := expect(t, call(t, s, "GET", "/v1/revisions/"+id, ""), http.StatusOK)
	if rev["source"] != "auto" || rev["engine"] != "rules" {
		t.Fatalf("auto round = %v", rev)
	}
	// The round ran to done with pending suggestions: nothing was accepted.
	rev = waitStatus(t, s, id, "done")
	suggestions := rev["suggestions"].([]any)
	if len(suggestions) == 0 {
		t.Fatalf("the auto round produced no suggestions: %v", rev)
	}
	for _, sg := range suggestions {
		if sg.(map[string]any)["state"] != "pending" {
			t.Fatalf("a suggestion was not pending: %v", sg)
		}
	}

	// The cap: twelve intake jobs queue at most autoTailorQueueCap rounds.
	var many []intakeJob
	for i := 0; i < 12; i++ {
		j := expect(t, call(t, s, "POST", "/v1/jobs", fmt.Sprintf(`{"raw_text":"Role %d at Acme\nSQL"}`, i)), 201)
		many = append(many, intakeJob{id: int64(j["id"].(float64)), fit: 100})
	}
	if n := s.autoTailorIntake(ctx, many); n != autoTailorQueueCap {
		t.Fatalf("cap: %d rounds queued, want %d", n, autoTailorQueueCap)
	}
}
