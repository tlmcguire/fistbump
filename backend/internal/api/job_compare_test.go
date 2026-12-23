package api

import (
	"fmt"
	"testing"
)

func compareJobID(t *testing.T, s *Server, body string) int64 {
	t.Helper()
	out := expect(t, call(t, s, "POST", "/v1/jobs", body), 201)
	return int64(out["id"].(float64))
}

// skillsFor sets a job's required technical skills, which the fake parser cannot infer.
func skillsFor(t *testing.T, s *Server, id int64, skills string) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE jobs SET req_tech_skills = ? WHERE id = ?`, skills, id); err != nil {
		t.Fatal(err)
	}
}

func TestJobCompare(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	putProfile(t, s) // skills: sql, excel
	a := compareJobID(t, s, `{"source":"manual","company_name":"Acme","position_title":"Data Analyst","location":"Austin, TX","work_mode":"Hybrid","pay_min":90000,"pay_max":110000,"raw_text":"Great team. Benefits: health insurance, 401(k) match, paid time off."}`)
	b := compareJobID(t, s, `{"source":"manual","company_name":"Globex","position_title":"Analyst","work_mode":"Remote","raw_text":"Analyst role"}`)
	skillsFor(t, s, a, `["sql","python"]`)
	skillsFor(t, s, b, `["sql"]`)
	if _, err := s.db.Exec(`INSERT INTO applications (job_id, profile_id, status) VALUES (?, 1, 'Interviewing')`, a); err != nil {
		t.Fatal(err)
	}

	body := fmt.Sprintf(`{"job_ids":[%d,%d]}`, a, b)
	out := expect(t, call(t, s, "POST", "/v1/jobs/compare", body), 200)
	jobs := out["jobs"].([]any)
	if len(jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(jobs))
	}
	first, second := jobs[0].(map[string]any), jobs[1].(map[string]any)
	if first["job_id"] != float64(a) || first["company_name"] != "Acme" || first["pay_mid"] != float64(100000) {
		t.Errorf("first = %v", first)
	}
	if first["stage"] != "Interviewing" || second["stage"] != "" {
		t.Errorf("stages = %v, %v", first["stage"], second["stage"])
	}
	sk := first["skills"].(map[string]any)
	if sk["analyzed"] != true || sk["fit_percent"] != float64(50) || sk["required_total"] != float64(2) ||
		len(sk["have"].([]any)) != 1 || len(sk["missing"].([]any)) != 1 || sk["missing"].([]any)[0] != "python" {
		t.Errorf("first skills = %v", sk)
	}
	if sk := second["skills"].(map[string]any); sk["fit_percent"] != float64(100) {
		t.Errorf("second skills = %v", sk)
	}
	if first["pay"] == nil || len(first["benefits"].(map[string]any)["found"].([]any)) == 0 {
		t.Errorf("first should carry a pay rating and benefits found: %v", first)
	}
	if second["pay_mid"] != float64(0) || first["fresh_at"] == "" {
		t.Errorf("second pay or freshness = %v", second)
	}
}

func TestJobCompareWithoutProfile(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	a := compareJobID(t, s, `{"source":"manual","company_name":"Acme","position_title":"Analyst"}`)
	b := compareJobID(t, s, `{"source":"manual","company_name":"Globex","position_title":"Analyst"}`)
	skillsFor(t, s, a, `["sql"]`)
	out := expect(t, call(t, s, "POST", "/v1/jobs/compare", fmt.Sprintf(`{"job_ids":[%d,%d]}`, a, b)), 200)
	sk := out["jobs"].([]any)[0].(map[string]any)["skills"].(map[string]any)
	if sk["analyzed"] != false || sk["fit_percent"] != nil {
		t.Errorf("skills without a profile = %v", sk)
	}
}

func TestJobCompareValidation(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	a := compareJobID(t, s, `{"source":"manual","company_name":"Acme","position_title":"Analyst"}`)
	expectField(t, call(t, s, "POST", "/v1/jobs/compare", fmt.Sprintf(`{"job_ids":[%d]}`, a)), "job_ids")
	expectField(t, call(t, s, "POST", "/v1/jobs/compare", `{"job_ids":[1,2,3,4]}`), "job_ids")
	expectField(t, call(t, s, "POST", "/v1/jobs/compare", fmt.Sprintf(`{"job_ids":[%d,%d]}`, a, a)), "job_ids")
	wantError(t, call(t, s, "POST", "/v1/jobs/compare", fmt.Sprintf(`{"job_ids":[%d,9999]}`, a)), 404, "not_found")
}
