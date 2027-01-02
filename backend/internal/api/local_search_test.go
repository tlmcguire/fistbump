package api

import (
	"fmt"
	"net/http"
	"testing"
)

// The round-5 instant search endpoint over the person's own data.
func TestSearchLocalAPI(t *testing.T) {
	s := newResumeServer(t)
	wantError(t, call(t, s, "GET", "/v1/search/local", ""), http.StatusUnprocessableEntity, "validation_failed")
	wantError(t, call(t, s, "GET", "/v1/search/local?q=%20%20", ""), http.StatusUnprocessableEntity, "validation_failed")
	wantError(t, call(t, s, "GET", "/v1/search/local?q=acme&limit=0", ""), http.StatusUnprocessableEntity, "validation_failed")
	wantError(t, call(t, s, "GET", "/v1/search/local?q=acme&limit=999", ""), http.StatusUnprocessableEntity, "validation_failed")

	putProfile(t, s)
	job := expect(t, call(t, s, "POST", "/v1/jobs",
		`{"source":"manual","company_name":"Acme Robotics","position_title":"Senior Kubernetes Engineer","raw_text":"SQL and Kubernetes"}`), 201)["id"]
	app := expect(t, call(t, s, "POST", "/v1/applications", fmt.Sprintf(`{"job_id":%v}`, job)), 201)

	out := expect(t, call(t, s, "GET", "/v1/search/local?q=acme", ""), 200)
	jobs, _ := out["jobs"].([]any)
	apps, _ := out["applications"].([]any)
	if len(jobs) != 1 || jobs[0].(map[string]any)["job_id"] != job {
		t.Fatalf("jobs = %v", jobs)
	}
	if len(apps) != 1 || apps[0].(map[string]any)["application_id"] != app["id"] {
		t.Fatalf("applications = %v", apps)
	}
	// The application also matches through its job's title, and a prefix word works.
	if out := expect(t, call(t, s, "GET", "/v1/search/local?q=kub", ""), 200); len(out["jobs"].([]any)) != 1 {
		t.Fatalf("prefix search = %v", out)
	}
	// A trashed job leaves the results. (Trashing a job that has an application is a 409 by
	// design, so this one is searched without an application.)
	job2 := expect(t, call(t, s, "POST", "/v1/jobs",
		`{"source":"manual","company_name":"Ghost Corp","position_title":"Phantom Engineer"}`), 201)["id"]
	if out := expect(t, call(t, s, "GET", "/v1/search/local?q=ghost", ""), 200); len(out["jobs"].([]any)) != 1 {
		t.Fatalf("job before trash = %v", out)
	}
	expect(t, call(t, s, "POST", fmt.Sprintf("/v1/jobs/%v/trash", job2), ""), 200)
	if out := expect(t, call(t, s, "GET", "/v1/search/local?q=ghost", ""), 200); len(out["jobs"].([]any)) != 0 {
		t.Fatalf("trashed job still found: %v", out)
	}
}
