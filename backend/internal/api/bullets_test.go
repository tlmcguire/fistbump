package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

type bulletOut struct {
	ID           int64    `json:"id"`
	Text         string   `json:"text"`
	Skills       []string `json:"skills"`
	Source       string   `json:"source"`
	ExperienceID *int64   `json:"experience_id"`
	Uses         int      `json:"uses"`
	Score        float64  `json:"score"`
	Why          []string `json:"why"`
	Gaps         []string `json:"gaps"`
	OnResume     bool     `json:"on_resume"`
}

func addBullet(t *testing.T, s *Server, body map[string]any) bulletOut {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/bullets", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %v: %d %s", body, rec.Code, rec.Body)
	}
	var b bulletOut
	json.Unmarshal(rec.Body.Bytes(), &b)
	return b
}

func suggestFor(t *testing.T, s *Server, jobID int64) []bulletOut {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/suggest", map[string]any{"job_id": jobID})
	if rec.Code != 200 {
		t.Fatalf("suggest: %d %s", rec.Code, rec.Body)
	}
	var out []bulletOut
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func newJob(t *testing.T, s *Server, req, pref []string) int64 {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": "Engineer",
		"source": "pasted", "raw_text": "Engineer at Acme"})
	var j struct{ ID int64 }
	json.Unmarshal(rec.Body.Bytes(), &j)
	if j.ID == 0 {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
	if req == nil {
		req = []string{}
	}
	if pref == nil {
		pref = []string{}
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/jobs/"+strconv.FormatInt(j.ID, 10), map[string]any{"raw_text": "Engineer at Acme", "req_tech_skills": req, "pref_tech_skills": pref}); rec.Code != 200 {
		t.Fatalf("job skills: %d %s", rec.Code, rec.Body)
	}
	return j.ID
}

func TestBulletBankCRUDAndValidation(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	b := addBullet(t, s, map[string]any{"text": "  - Cut p95 latency 40% by caching hot Postgres queries  ", "skills": []string{"PostgreSQL", "postgres", "Caching"}})
	if b.Text != "Cut p95 latency 40% by caching hot Postgres queries" || b.Source != "manual" || b.Uses != 0 {
		t.Fatalf("created %+v", b)
	}
	if len(b.Skills) != 2 || b.Skills[0] != "postgresql" {
		t.Errorf("skills not normalised and deduplicated: %v", b.Skills)
	}

	// no list sent: the skill dictionary fills it from the text
	auto := addBullet(t, s, map[string]any{"text": "Built a React dashboard on a Python API"})
	if len(auto.Skills) < 2 {
		t.Errorf("skills not read from the text: %v", auto.Skills)
	}
	// an explicit empty list stays empty
	if empty := addBullet(t, s, map[string]any{"text": "Mentored two interns", "skills": []string{}}); len(empty.Skills) != 0 {
		t.Errorf("empty list was filled: %v", empty.Skills)
	}

	for name, body := range map[string]map[string]any{
		"blank":       {"text": "  -  "},
		"too long":    {"text": strings.Repeat("x", maxBulletText+1)},
		"bad source":  {"text": "Valid text", "source": "scraped"},
		"many skills": {"text": "Valid text two", "skills": []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10", "a11", "a12", "a13"}},
		"no role":     {"text": "Valid text three", "experience_id": 999},
	} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets", body); rec.Code != 422 {
			t.Errorf("%s accepted: %d %s", name, rec.Code, rec.Body)
		}
	}
	// the same bullet twice, in any case, is a conflict
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets", map[string]any{"text": "CUT P95 LATENCY 40% BY CACHING HOT POSTGRES QUERIES"}); rec.Code != http.StatusConflict {
		t.Errorf("duplicate: %d", rec.Code)
	}

	id := strconv.FormatInt(b.ID, 10)
	rec := apiJSON(t, s, http.MethodPut, "/v1/bullets/"+id, map[string]any{"text": "Cut p95 latency 40%", "skills": []string{"postgres"}})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"Cut p95 latency 40%"`) {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/bullets/"+id, map[string]any{"text": "Mentored two interns"}); rec.Code != http.StatusConflict {
		t.Errorf("update into a duplicate: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/bullets/9999", map[string]any{"text": "Nobody"}); rec.Code != 404 {
		t.Errorf("update missing: %d", rec.Code)
	}

	// filters: skill matches under any spelling, q is part of the text
	list := func(q string) []bulletOut {
		var out []bulletOut
		json.Unmarshal(apiJSON(t, s, http.MethodGet, "/v1/bullets"+q, nil).Body.Bytes(), &out)
		return out
	}
	if got := list(""); len(got) != 3 {
		t.Errorf("list: %d", len(got))
	}
	if got := list("?skill=PostgreSQL"); len(got) != 1 || got[0].ID != b.ID {
		t.Errorf("skill filter: %+v", got)
	}
	if got := list("?q=INTERNS"); len(got) != 1 {
		t.Errorf("q filter: %+v", got)
	}
	if got := list("?skill=rust"); len(got) != 0 {
		t.Errorf("unknown skill matched: %+v", got)
	}

	if rec := apiJSON(t, s, http.MethodDelete, "/v1/bullets/"+id, nil); rec.Code != http.StatusNoContent {
		t.Errorf("delete: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/bullets/"+id, nil); rec.Code != 404 {
		t.Errorf("delete again: %d", rec.Code)
	}

	// the role a bullet came from may go; the bullet stays
	p := apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada"})
	_ = p
	exp := apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{"job_title": "Dev", "company_name": "Co", "start_date": "2020-01-01", "description": "- Did things"})
	var e struct{ ID int64 }
	json.Unmarshal(exp.Body.Bytes(), &e)
	fromRole := addBullet(t, s, map[string]any{"text": "Did things well", "source": "resume", "experience_id": e.ID})
	if fromRole.ExperienceID == nil || fromRole.Source != "resume" {
		t.Fatalf("role link: %+v", fromRole)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/resume/experiences/"+strconv.FormatInt(e.ID, 10), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete role: %d %s", rec.Code, rec.Body)
	}
	for _, x := range list("?q=things") {
		if x.ID == fromRole.ID && x.ExperienceID != nil {
			t.Errorf("bullet still points at the deleted role")
		}
	}
}

func TestBulletSkillsFromText(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/skills", map[string]any{"text": "Migrated the JavaScript monolith to Kubernetes"})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "kubernetes") || !strings.Contains(rec.Body.String(), "javascript") {
		t.Errorf("skills: %d %s", rec.Code, rec.Body)
	}
}

func TestBulletSuggestRanksWithSynonymsAndGaps(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	// the resume shows SQL only; the job wants JavaScript (a gap) and SQL
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada"})
	apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{"job_title": "Analyst", "company_name": "Co", "start_date": "2020-01-01",
		"skills": []string{"sql"}, "description": "- Wrote SQL reports"})
	job := newJob(t, s, []string{"JavaScript", "SQL"}, []string{"Docker"})

	js := addBullet(t, s, map[string]any{"text": "Shipped a JS checkout flow used by 2M people", "skills": []string{"js"}}) // js is an alias of JavaScript
	sql := addBullet(t, s, map[string]any{"text": "Halved report time by tuning SQL queries", "skills": []string{"sql"}})
	docker := addBullet(t, s, map[string]any{"text": "Containerised the build with Docker", "skills": []string{"docker"}})
	addBullet(t, s, map[string]any{"text": "Organised the team offsite", "skills": []string{"planning"}}) // no overlap
	textOnly := addBullet(t, s, map[string]any{"text": "Wrote SQL migrations for a billing rewrite", "skills": []string{}})

	got := suggestFor(t, s, job)
	var ids []int64
	for _, g := range got {
		ids = append(ids, g.ID)
	}
	// JavaScript is required and a gap: it outranks SQL (required, has evidence) and Docker (preferred)
	// Docker is preferred and a gap (1 x 1.5); the text-only SQL match is 3 x 0.5. Equal scores, so the older bullet leads.
	want := []int64{js.ID, sql.ID, docker.ID, textOnly.ID}
	if len(ids) != len(want) {
		t.Fatalf("ranked %v, want %v: %+v", ids, want, got)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ranked %v, want %v: %+v", ids, want, got)
		}
	}
	if got[0].Why[0] != "JavaScript" || len(got[0].Gaps) != 1 || got[0].Gaps[0] != "JavaScript" {
		t.Errorf("why/gaps for the synonym match: %+v", got[0])
	}
	if len(got[1].Gaps) != 0 || got[1].Why[0] != "SQL" {
		t.Errorf("sql bullet: %+v", got[1])
	}
	if got[3].Score >= got[1].Score {
		t.Errorf("a skill only the text names scored %v, not below %v", got[3].Score, got[1].Score)
	}
	// not a model: the same call twice gives the same answer
	again := suggestFor(t, s, job)
	for i := range got {
		if again[i].ID != got[i].ID || again[i].Score != got[i].Score {
			t.Errorf("order changed between calls")
		}
	}
}

func TestBulletSuggestTiesAreDeterministicAndCapped(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	job := newJob(t, s, []string{"Go"}, nil)
	var ids []int64
	for i := 0; i < 13; i++ {
		b := addBullet(t, s, map[string]any{"text": "Built Go service number " + strconv.Itoa(i), "skills": []string{"go"}})
		ids = append(ids, b.ID)
	}
	got := suggestFor(t, s, job)
	if len(got) != maxBulletSuggestions {
		t.Fatalf("returned %d, want the cap of %d", len(got), maxBulletSuggestions)
	}
	// equal scores and equal matches: oldest first, every time
	for i, g := range got {
		if g.ID != ids[i] {
			t.Fatalf("position %d is bullet %d, want %d", i, g.ID, ids[i])
		}
	}
}

func TestBulletSuggestWithoutSkillsOrBank(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	bare := newJob(t, s, nil, nil)
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/suggest", map[string]any{"job_id": bare}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("empty bank: %d %s", rec.Code, rec.Body)
	}
	addBullet(t, s, map[string]any{"text": "Built Go services", "skills": []string{"go"}})
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/suggest", map[string]any{"job_id": bare}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("job with no skills: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/suggest", map[string]any{"job_id": 4040}); rec.Code != 404 {
		t.Errorf("missing job: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/suggest", map[string]any{}); rec.Code != 422 {
		t.Errorf("no job_id: %d", rec.Code)
	}
}

func TestBulletInsertGoesThroughTheRevision(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	ctx := context.Background()
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada"})
	mk := func(desc string) int64 {
		rec := apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{"job_title": "Dev", "company_name": "Co" + desc[:3], "start_date": "2020-01-01", "description": desc})
		var e struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &e)
		return e.ID
	}
	exp := mk("- Wrote SQL reports\n- Ran the data team")
	bare := apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{"job_title": "Intern", "company_name": "Empty Ltd", "start_date": "2019-01-01"})
	var bareExp struct{ ID int64 }
	json.Unmarshal(bare.Body.Bytes(), &bareExp)

	job := newJob(t, s, []string{"Go"}, nil)
	rev, err := s.store.CreateRevision(ctx, job, nil, "rules", "manual")
	if err != nil {
		t.Fatal(err)
	}
	b := addBullet(t, s, map[string]any{"text": "Shipped a Go service handling 5k req/s", "skills": []string{"go"}})
	path := "/v1/bullets/" + strconv.FormatInt(b.ID, 10) + "/insert"
	body := map[string]any{"revision_id": rev.ID, "experience_id": exp}

	// a round still running cannot take it
	if rec := apiJSON(t, s, http.MethodPost, path, body); rec.Code != http.StatusConflict {
		t.Fatalf("before the round is done: %d %s", rec.Code, rec.Body)
	}
	if err := s.store.StartRevision(ctx, rev.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.store.CompleteRevision(ctx, rev.ID, "rules", []models.Suggestion{}); err != nil {
		t.Fatal(err)
	}

	rec := apiJSON(t, s, http.MethodPost, path, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("insert: %d %s", rec.Code, rec.Body)
	}
	var sg models.Suggestion
	json.Unmarshal(rec.Body.Bytes(), &sg)
	if sg.State != "pending" || sg.Section != "experience" || sg.TargetID == nil || *sg.TargetID != exp ||
		sg.OriginalText != `\- Wrote SQL reports`+"\n"+`\- Ran the data team` ||
		!strings.HasSuffix(sg.ProposedText, "\n"+`\- Shipped a Go service handling 5k req/s`) || !strings.Contains(sg.Reason, "bullet bank") {
		t.Fatalf("suggestion: %+v", sg)
	}
	// it is an ordinary suggestion: it lists with the revision, and accepting it applies to the tailored resume
	if rec := apiJSON(t, s, http.MethodPost, "/v1/revisions/"+strconv.FormatInt(rev.ID, 10)+"/suggestions/"+strconv.FormatInt(sg.ID, 10)+"/accept", nil); rec.Code != 200 {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	tr := apiJSON(t, s, http.MethodPost, "/v1/tailored-resumes", map[string]any{"revision_id": rev.ID})
	if tr.Code != http.StatusCreated || !strings.Contains(tr.Body.String(), "Shipped a Go service handling 5k req/s") || strings.Contains(tr.Body.String(), `"warnings":["`) {
		t.Fatalf("tailored: %d %s", tr.Code, tr.Body)
	}

	// uses went up; a second insert of the same bullet into the same role is refused
	var uses []bulletOut
	json.Unmarshal(apiJSON(t, s, http.MethodGet, "/v1/bullets", nil).Body.Bytes(), &uses)
	if uses[0].Uses != 1 {
		t.Errorf("uses = %d", uses[0].Uses)
	}
	if rec := apiJSON(t, s, http.MethodPost, path, body); rec.Code != http.StatusConflict {
		t.Errorf("same bullet again: %d", rec.Code)
	}
	// a role with no text, a missing role, a missing bullet
	if rec := apiJSON(t, s, http.MethodPost, path, map[string]any{"revision_id": rev.ID, "experience_id": bareExp.ID}); rec.Code != http.StatusConflict {
		t.Errorf("role with no text: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, path, map[string]any{"revision_id": rev.ID, "experience_id": 9999}); rec.Code != 422 {
		t.Errorf("missing role: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/bullets/9999/insert", body); rec.Code != 404 {
		t.Errorf("missing bullet: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, path, map[string]any{"experience_id": exp}); rec.Code != 422 {
		t.Errorf("no revision: %d", rec.Code)
	}
}

func TestBulletSuggestMarksBulletsAlreadyOnTheResume(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada"})
	apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{"job_title": "Dev", "company_name": "Co", "start_date": "2020-01-01", "description": "- Built Go services"})
	job := newJob(t, s, []string{"Go"}, nil)
	addBullet(t, s, map[string]any{"text": "Built Go services", "skills": []string{"go"}})
	got := suggestFor(t, s, job)
	if len(got) != 1 || !got[0].OnResume {
		t.Errorf("not marked: %+v", got)
	}
}

func TestBulletBankIsInTheFullExport(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	addBullet(t, s, map[string]any{"text": "Exported bullet text", "skills": []string{"go"}})
	if body := apiJSON(t, s, http.MethodGet, "/v1/export/full", nil).Body.String(); !strings.Contains(body, `"bullet_bank"`) || !strings.Contains(body, "Exported bullet text") {
		t.Errorf("export lacks the bank")
	}
}
