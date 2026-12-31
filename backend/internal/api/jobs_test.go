package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/analyze"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
)

// fakeParse stands in for the parser, so these tests check the routes and not the heuristics. It
// finds "sql" when the text says SQL and infers company and title from "Title at Company".
func fakeParse(raw string) parser.Result {
	res := parser.Result{Description: "desc", ReqTechSkills: []string{}, PrefTechSkills: []string{},
		ReqSoftSkills: []string{}, PrefSoftSkills: []string{}, Requirements: []string{}}
	if strings.Contains(raw, "SQL") {
		res.ReqTechSkills = []string{"sql"}
	}
	first, _, _ := strings.Cut(raw, "\n")
	if title, company, ok := strings.Cut(first, " at "); ok {
		res.Inferred = parser.Inferred{CompanyName: company, PositionTitle: title, WorkMode: "Hybrid"}
	}
	res.Hidden = strings.Count(raw, "​")
	return res
}

func newJobServer(t *testing.T, f jobFetcher) *Server {
	t.Helper()
	s := newTestServer(t, f)
	s.parse, s.analyze = fakeParse, fakeAnalyze
	return s
}

func TestJobParse(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	out := expect(t, call(t, s, "POST", "/v1/jobs/parse", `{"raw_text":"Analyst at Acme\n​SQL"}`), 200)
	if out["inferred"].(map[string]any)["company_name"] != "Acme" || out["req_tech_skills"].([]any)[0] != "sql" {
		t.Errorf("parse = %v", out)
	}
	if out["hidden_text"].(map[string]any)["characters"] != float64(1) {
		t.Errorf("hidden_text = %v", out["hidden_text"])
	}
	if out := expect(t, call(t, s, "POST", "/v1/jobs/parse", `{"raw_text":"plain"}`), 200); out["hidden_text"] != nil {
		t.Errorf("hidden_text = %v, want null", out["hidden_text"])
	}
	expectField(t, call(t, s, "POST", "/v1/jobs/parse", `{"raw_text":"  "}`), "raw_text")
	if n := len(expect(t, call(t, s, "GET", "/v1/jobs", ""), 200)); n != 0 {
		t.Error("parse must not write")
	}
}

func TestJobCreatePasted(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	out := expect(t, call(t, s, "POST", "/v1/jobs", `{"source":"pasted","raw_text":"Data Analyst at Acme Corp\nSQL",
		"company_url":"https://acme.com/careers"}`), 201)
	if out["company_name"] != "Acme Corp" || out["position_title"] != "Data Analyst" || out["work_mode"] != "Hybrid" {
		t.Errorf("inferred fields = %v", out)
	}
	if out["req_tech_skills"].([]any)[0] != "sql" || out["company_url"] != "https://acme.com/careers" || out["hidden_text"] != nil {
		t.Errorf("created = %v", out)
	}
	// Given values win over inferred ones.
	out = expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Data Analyst at Acme","company_name":"Globex","work_mode":"Remote"}`), 201)
	if out["company_name"] != "Globex" || out["work_mode"] != "Remote" || out["source"] != "pasted" {
		t.Errorf("given values = %v", out)
	}

	expectField(t, call(t, s, "POST", "/v1/jobs", `{"source":"pasted","raw_text":"no title line"}`), "company_name")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"source":"pasted"}`), "raw_text")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"source":"greenhouse","raw_text":"x"}`), "source")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"A at B","company_url":"http://acme.com"}`), "company_url")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"A at B","listing_url":"javascript:alert(1)"}`), "listing_url")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"A at B","work_mode":"Sometimes"}`), "work_mode")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"A at B","pay_min":10,"pay_max":5}`), "pay_min")
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"A at B","color":"red"}`), "color")
}

func TestJobManualFlow(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	out := expect(t, call(t, s, "POST", "/v1/jobs", `{"source":"manual","company_name":"Acme","position_title":"Analyst",
		"raw_text":"SQL","company_url":"https://acme.com"}`), 201)
	if len(out["req_tech_skills"].([]any)) != 0 {
		t.Errorf("a manual job is not parsed: %v", out)
	}
	id := fmt.Sprint(out["id"])
	expectField(t, call(t, s, "POST", "/v1/jobs", `{"source":"manual","position_title":"Analyst"}`), "company_name")

	list := expect2(t, call(t, s, "GET", "/v1/jobs?q=acm", ""))
	if len(list) != 1 || list[0]["raw_text"] != nil {
		t.Errorf("list = %v", list)
	}
	expectField(t, call(t, s, "GET", "/v1/jobs?archived=yes", ""), "archived")
	expectField(t, call(t, s, "GET", "/v1/jobs?limit=500", ""), "limit")

	// New raw_text re-runs the parser; null clears an optional field; read-only fields are ignored.
	out = expect(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"raw_text":"Needs SQL","company_url":null,"source":"greenhouse"}`), 200)
	if out["req_tech_skills"].([]any)[0] != "sql" || out["company_url"] != nil || out["source"] != "manual" {
		t.Errorf("update = %v", out)
	}
	// Skill lists given with raw_text are kept as given.
	out = expect(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"raw_text":"Needs SQL again","req_tech_skills":["go"]}`), 200)
	if out["req_tech_skills"].([]any)[0] != "go" {
		t.Errorf("skills given = %v", out["req_tech_skills"])
	}
	out = expect(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"position_title":"Senior Analyst"}`), 200)
	if out["position_title"] != "Senior Analyst" || out["req_tech_skills"].([]any)[0] != "go" {
		t.Errorf("partial update = %v", out)
	}
	expectField(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"position_title":"  "}`), "position_title")
	expectField(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"pay_min":"lots"}`), "pay_min")
	expectField(t, call(t, s, "PUT", "/v1/jobs/"+id, `{"color":"red"}`), "color")
	wantError(t, call(t, s, "PUT", "/v1/jobs/99", `{}`), 404, "not_found")

	expect(t, call(t, s, "GET", "/v1/jobs/"+id, ""), 200)
	if rec := call(t, s, "DELETE", "/v1/jobs/"+id, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	wantError(t, call(t, s, "GET", "/v1/jobs/"+id, ""), 404, "not_found")
}

// expect2 checks a 200 list response and returns its items.
func expect2(t *testing.T, rec *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// fakeAnalyze matches a job skill when the master lists it, without the real package's rules.
func fakeAnalyze(j models.Job, m models.Master) analyze.Result {
	have := map[string]bool{}
	for _, skill := range m.Skills() {
		have[skill] = true
	}
	r := analyze.Result{JobID: j.ID, Score: 1}
	r.Required.Tech = analyze.Group{Matched: []analyze.Match{}, Missing: []string{}}
	for _, skill := range j.ReqTechSkills {
		if have[skill] {
			r.Required.Tech.Matched = append(r.Required.Tech.Matched, analyze.Match{Skill: skill, ExperienceIDs: []int64{}})
		} else {
			r.Required.Tech.Missing = append(r.Required.Tech.Missing, skill)
		}
	}
	if n := len(j.ReqTechSkills); n > 0 {
		r.Score = float64(len(r.Required.Tech.Matched)) / float64(n)
	}
	return r
}

func TestJobDeleteWithApplication(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	putProfile(t, s)
	out := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Analyst at Acme"}`), 201)
	res, err := s.db.Exec(`INSERT INTO applications (job_id, profile_id) VALUES (?, 1)`, out["id"])
	if err != nil {
		t.Fatal(err)
	}
	appID, _ := res.LastInsertId()
	rec := call(t, s, "DELETE", fmt.Sprintf("/v1/jobs/%v", out["id"]), "")
	body := decodeError(t, rec)
	if rec.Code != 409 || body.Error.Code != "conflict" || body.Error.Details["application_id"] != float64(appID) {
		t.Errorf("delete = %d %+v, want 409 naming application %d", rec.Code, body.Error, appID)
	}
}

func TestJobAnalyze(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	out := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Analyst at Acme\nSQL"}`), 201)
	path := fmt.Sprintf("/v1/jobs/%v/analyze", out["id"])
	wantError(t, call(t, s, "POST", path, ""), 409, "conflict")
	wantError(t, call(t, s, "POST", "/v1/jobs/99/analyze", ""), 404, "not_found")

	putProfile(t, s) // skills: sql, excel
	res := expect(t, call(t, s, "POST", path, ""), 200)
	matched := res["required"].(map[string]any)["tech"].(map[string]any)["matched"].([]any)
	if res["job_id"] != out["id"] || res["score"] != float64(1) || len(matched) != 1 {
		t.Errorf("analysis = %v", res)
	}
	if _, ok := res["duration_ms"]; !ok {
		t.Error("analysis has no duration_ms")
	}
}

// An unsaved posting, such as a search result, gets the same breakdown and nothing is written.
func TestJobAnalyzeText(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	body := `{"raw_text":"Analyst at Acme\nSQL"}`
	wantError(t, call(t, s, "POST", "/v1/jobs/analyze", body), 409, "conflict")
	wantError(t, call(t, s, "POST", "/v1/jobs/analyze", `{"raw_text":" "}`), 422, "validation_failed")

	putProfile(t, s) // skills: sql, excel
	res := expect(t, call(t, s, "POST", "/v1/jobs/analyze", body), 200)
	matched := res["required"].(map[string]any)["tech"].(map[string]any)["matched"].([]any)
	if res["score"] != float64(1) || len(matched) != 1 {
		t.Errorf("analysis = %v", res)
	}
	if n := len(expect2(t, call(t, s, "GET", "/v1/jobs", ""))); n != 0 {
		t.Errorf("analyzing saved %d jobs", n)
	}
}

// postingFetcher serves canned postings by job id. An id in closed is a 404; in broken, a 502.
type postingFetcher struct {
	text   string
	closed map[string]bool
	broken map[string]bool
}

func (f *postingFetcher) FetchJob(_ context.Context, board, jobID string) (connectors.Posting, error) {
	switch {
	case f.closed[jobID]:
		return connectors.Posting{}, greenhouse.ErrorNotFound
	case f.broken[jobID]:
		return connectors.Posting{}, fmt.Errorf("%w: boom", greenhouse.ErrorUpstream)
	}
	site := "https://acme.com/jobs/" + jobID
	return connectors.Posting{ExternalID: jobID, Board: board, CompanyName: "Acme", PositionTitle: "Analyst " + jobID,
		Location: "Remote - US", ListingURL: "https://job-boards.greenhouse.io/" + board + "/jobs/" + jobID,
		CompanyURL: &site, RawText: f.text}, nil
}

func TestGreenhouseImport(t *testing.T) {
	f := &postingFetcher{text: "Knows SQL", closed: map[string]bool{"404": true}, broken: map[string]bool{"500": true}}
	s := newJobServer(t, f)
	const one = `{"postings":[{"board":"acme","external_id":"1"},{"board":"acme","external_id":"2"},{"board":"acme","external_id":"1"}]}`
	out := expect(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", one), 200)
	imported := out["imported"].([]any)
	if len(imported) != 2 || len(out["refreshed"].([]any)) != 0 {
		t.Fatalf("first import = %v", out)
	}
	j := imported[0].(map[string]any)
	if j["source"] != "greenhouse" || j["board"] != "acme" || j["company_url"] != "https://acme.com/jobs/1" ||
		j["work_mode"] != "Remote" || j["req_tech_skills"].([]any)[0] != "sql" {
		t.Errorf("imported job = %v", j)
	}

	f.text = "Knows SQL and more"
	out = expect(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"postings":[{"board":"acme","external_id":"1"}]}`), 200)
	refreshed := out["refreshed"].([]any)
	if len(out["imported"].([]any)) != 0 || len(refreshed) != 1 || refreshed[0].(map[string]any)["id"] != j["id"] {
		t.Fatalf("second import = %v; want the same row refreshed", out)
	}
	if refreshed[0].(map[string]any)["raw_text"] != "Knows SQL and more" {
		t.Errorf("refresh kept old text: %v", refreshed[0])
	}

	// A closed posting fails the whole import and writes nothing.
	rec := call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"postings":[{"board":"acme","external_id":"3"},{"board":"acme","external_id":"404"}]}`)
	body := decodeError(t, rec)
	if rec.Code != 404 || body.Error.Code != "not_found" || body.Error.Details["external_id"] != "404" {
		t.Errorf("closed posting = %d %+v, want 404 naming external_id 404", rec.Code, body.Error)
	}
	if list := expect2(t, call(t, s, "GET", "/v1/jobs", "")); len(list) != 2 {
		t.Errorf("jobs after a failed import = %d, want 2", len(list))
	}
	wantError(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"postings":[{"board":"acme","external_id":"500"}]}`), 502, "upstream_error")

	expectField(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"postings":[]}`), "postings")
	wantError(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"postings":[{"board":"Bad Board","external_id":"1"}]}`), 422, "validation_failed")
	expectField(t, call(t, s, "POST", "/v1/connectors/greenhouse/import", `{"external_ids":["1"]}`), "external_ids")
}

func TestSearchSkillScorerNeedsProfile(t *testing.T) {
	f := &fakeSearcher{}
	s := newSearchServer(t, f)
	s.parse, s.analyze = fakeParse, fakeAnalyze
	call(t, s, "POST", "/v1/connectors/greenhouse/fetch", `{"query":{"keywords":["analyst"]}}`)
	if f.gotQuery.SkillScore != nil {
		t.Error("without a profile, search must not score skills")
	}
	putProfile(t, s) // skills: sql, excel
	call(t, s, "POST", "/v1/connectors/greenhouse/fetch", `{"query":{"keywords":["analyst"]}}`)
	if f.gotQuery.SkillScore == nil {
		t.Fatal("with a profile, search should get a skill scorer")
	}
	if got := f.gotQuery.SkillScore("Needs SQL"); got != 1 {
		t.Errorf("score for a posting the resume fits = %v, want 1", got)
	}
}

// TestSearchCanTurnTheResumeOff checks that a search with use_resume false is neither rated
// against the resume nor filtered by fit, even when the request still asks for a fit filter.
func TestSearchCanTurnTheResumeOff(t *testing.T) {
	f := &fakeSearcher{}
	s := newSearchServer(t, f)
	s.parse, s.analyze = fakeParse, fakeAnalyze
	putProfile(t, s) // skills: sql, excel
	call(t, s, "POST", "/v1/connectors/greenhouse/fetch", `{"query":{"keywords":["analyst"],"use_resume":false,"min_fit":80,"max_missing":0}}`)
	if f.gotQuery.SkillScore != nil {
		t.Error("with the resume off, postings must not be scored against the resume")
	}
	if f.gotQuery.FitOf != nil {
		t.Error("with the resume off, postings must not be rated for fit")
	}
	if f.gotQuery.MinFit != 0 || f.gotQuery.MaxMissing != nil {
		t.Errorf("with the resume off, the fit filters must not apply: min_fit %d, max_missing %v", f.gotQuery.MinFit, f.gotQuery.MaxMissing)
	}
	// With the resume on, the same request keeps the fit filters and rates the postings.
	call(t, s, "POST", "/v1/connectors/greenhouse/fetch", `{"query":{"keywords":["analyst"],"use_resume":true,"min_fit":80,"max_missing":0}}`)
	if f.gotQuery.SkillScore == nil || f.gotQuery.FitOf == nil {
		t.Error("with the resume on, postings must be rated")
	}
	if f.gotQuery.MinFit != 80 || f.gotQuery.MaxMissing == nil || *f.gotQuery.MaxMissing != 0 {
		t.Errorf("fit filters = min_fit %d, max_missing %v; want 80 and 0", f.gotQuery.MinFit, f.gotQuery.MaxMissing)
	}
}

// TestJobCreateWithRealParser runs a pasted job through the real parser and analyzer, end to end:
// inferred fields fill the job, and a posting the parser can infer nothing from is a 422.
func TestJobCreateWithRealParser(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{}) // parser.Parse and analyze.Run, not the fakes
	body, _ := json.Marshal(map[string]string{"raw_text": "Data Analyst\nTidewater Logistics, Inc.\nSavannah, GA\n\n" +
		"Requirements\n- 2+ years of SQL\n- Advanced Excel\n- Tableau or Power BI\n\nThis position is on-site.​"})
	out := expect(t, call(t, s, "POST", "/v1/jobs", string(body)), 201)
	if out["company_name"] != "Tidewater Logistics, Inc." || out["position_title"] != "Data Analyst" ||
		out["location"] != "Savannah, GA" || out["work_mode"] != "On-site" {
		t.Errorf("inferred fields = %v", out)
	}
	if got := fmt.Sprint(out["req_tech_skills"]); got != "[excel power bi sql tableau]" {
		t.Errorf("req_tech_skills = %s", got)
	}
	if out["hidden_text"].(map[string]any)["characters"] != float64(1) {
		t.Errorf("hidden_text = %v", out["hidden_text"])
	}

	putProfile(t, s) // skills: sql, excel
	res := expect(t, call(t, s, "POST", fmt.Sprintf("/v1/jobs/%v/analyze", out["id"]), ""), 200)
	if res["score"] != 0.75 {
		t.Errorf("score = %v, want 0.75 (sql and excel, plus half credit for tableau and power bi, which excel suggests)", res["score"])
	}

	// One long sentence: no title line, no company, so the job cannot be saved.
	body, _ = json.Marshal(map[string]string{"raw_text": strings.Repeat("we need someone who knows sql and excel well ", 3)})
	expectField(t, call(t, s, "POST", "/v1/jobs", string(body)), "company_name")
}

// The batch endpoint answers one round trip for many jobs: Home's gap tip used to fire one
// analyze call per active job.
func TestJobAnalyzeBatch(t *testing.T) {
	s := newJobServer(t, &fakeFetcher{})
	a := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Analyst at Acme\nSQL"}`), 201)
	b := expect(t, call(t, s, "POST", "/v1/jobs", `{"raw_text":"Engineer at Beta\nKubernetes"}`), 201)

	wantError(t, call(t, s, "POST", "/v1/jobs/analyze-batch", `{"ids":[]}`), 422, "validation_failed")
	wantError(t, call(t, s, "POST", "/v1/jobs/analyze-batch", `{"ids":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,35,36,37,38,39,40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59,60,61,62,63,64,65,66,67,68,69,70,71,72,73,74,75,76,77,78,79,80,81,82,83,84,85,86,87,88,89,90,91,92,93,94,95,96,97,98,99,100,101]}`), 422, "validation_failed")
	// No profile yet.
	wantError(t, call(t, s, "POST", "/v1/jobs/analyze-batch", fmt.Sprintf(`{"ids":[%v,%v]}`, a["id"], b["id"])), 409, "conflict")

	putProfile(t, s) // skills: sql, excel
	out := expect(t, call(t, s, "POST", "/v1/jobs/analyze-batch",
		fmt.Sprintf(`{"ids":[%v,9999,%v,%v]}`, a["id"], b["id"], a["id"])), 200)
	results := out["results"].([]any)
	if len(results) != 3 { // the repeated id is analyzed once
		t.Fatalf("results = %v", results)
	}
	first := results[0].(map[string]any)
	if first["job_id"] != a["id"] || first["error"] != nil {
		t.Errorf("first entry = %v", first)
	}
	res := first["result"].(map[string]any)
	matched := res["required"].(map[string]any)["tech"].(map[string]any)["matched"].([]any)
	if len(matched) != 1 || res["score"] != float64(1) {
		t.Errorf("first result = %v", res)
	}
	second := results[1].(map[string]any)
	if second["job_id"] != float64(9999) || second["error"] != "not_found" || second["result"] != nil {
		t.Errorf("unknown id entry = %v", second)
	}
}
