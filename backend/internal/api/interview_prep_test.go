package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// The round-5 interview-stage auto-prep: moving an application to Interviewing builds a
// deterministic prep pack, the first read of it builds one when the hook missed it, and a bulk
// move does the same.
func TestInterviewPrepPack(t *testing.T) {
	s := newResumeServer(t)
	putProfile(t, s)
	job := expect(t, call(t, s, "POST", "/v1/jobs",
		`{"raw_text":"Data Engineer at Acme Robotics\nRequirements:\n- SQL\n- Kubernetes\n- Design ETL pipelines"}`), 201)["id"]

	// No pack before the stage moves.
	wantError(t, call(t, s, "GET", fmt.Sprintf("/v1/applications/%v/prep?x=1", job), ""), http.StatusNotFound, "not_found") // unknown application id

	app := expect(t, call(t, s, "POST", "/v1/applications", fmt.Sprintf(`{"job_id":%v,"notes":"Referral from the data team"}`, job)), 201)
	id := app["id"]

	// The stage change to Interviewing builds the pack.
	expect(t, call(t, s, "PUT", fmt.Sprintf("/v1/applications/%v", id), `{"status":"Interviewing"}`), 200)
	out := expect(t, call(t, s, "GET", fmt.Sprintf("/v1/applications/%v/prep", id), ""), 200)
	prep, _ := out["prep"].(map[string]any)
	if prep == nil {
		t.Fatalf("prep missing: %v", out)
	}
	pjob, _ := prep["job"].(map[string]any)
	if pjob["company_name"] != "Acme Robotics" || !strings.Contains(fmt.Sprint(pjob["position_title"]), "Data Engineer") {
		t.Errorf("job = %v", pjob)
	}
	if prep["notes"] != "Referral from the data team" {
		t.Errorf("notes = %v", prep["notes"])
	}
	questions, _ := prep["questions"].([]any)
	if len(questions) < 4 {
		t.Fatalf("questions = %v", questions)
	}
	if !strings.Contains(fmt.Sprint(questions[0]), "first ninety days") {
		t.Errorf("first question = %v", questions[0])
	}
	// A skill or requirement the parser found shapes a question.
	all := fmt.Sprint(questions)
	if !strings.Contains(all, "SQL") && !strings.Contains(all, "Kubernetes") && !strings.Contains(all, "ETL") {
		t.Errorf("no skill or requirement question among %v", questions)
	}

	// The second read answers the stored pack: the same generated_at.
	first := out["generated_at"]
	again := expect(t, call(t, s, "GET", fmt.Sprintf("/v1/applications/%v/prep", id), ""), 200)
	if again["generated_at"] != first {
		t.Errorf("pack was rebuilt: %v then %v", first, again["generated_at"])
	}

	// An application the hook never saw gets its pack on the first read. (Applications are
	// unique per job, so each extra application needs its own job.)
	job2 := expect(t, call(t, s, "POST", "/v1/jobs", `{"source":"manual","company_name":"Beta Cloud","position_title":"Platform Engineer"}`), 201)["id"]
	job3 := expect(t, call(t, s, "POST", "/v1/jobs", `{"source":"manual","company_name":"Gamma Data","position_title":"Analytics Engineer"}`), 201)["id"]
	app2 := expect(t, call(t, s, "POST", "/v1/applications", fmt.Sprintf(`{"job_id":%v}`, job2)), 201)
	out2 := expect(t, call(t, s, "GET", fmt.Sprintf("/v1/applications/%v/prep", app2["id"]), ""), 200)
	if out2["prep"] == nil || out2["generated_at"] == nil {
		t.Fatalf("lazy pack = %v", out2)
	}

	// A bulk move to Interviewing builds packs too.
	app3 := expect(t, call(t, s, "POST", "/v1/applications", fmt.Sprintf(`{"job_id":%v}`, job3)), 201)
	expect(t, call(t, s, "POST", "/v1/applications/bulk-status",
		fmt.Sprintf(`{"ids":[%v],"status":"Interviewing"}`, app3["id"])), 200)
	if out3 := expect(t, call(t, s, "GET", fmt.Sprintf("/v1/applications/%v/prep", app3["id"]), ""), 200); out3["prep"] == nil {
		t.Fatalf("bulk pack = %v", out3)
	}
}
