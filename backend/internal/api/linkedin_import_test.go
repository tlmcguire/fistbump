package api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Item 91. The fixtures are invented; no real export is used.

func liZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

const (
	liApps = "Application Date,Contact Email,Contact Phone Number,Company Name,Job Title,Job Url,Resume Name,Question And Answers\n" +
		"01/05/2022,me@example.com,555-010-2020,Acme Robotics,Backend Engineer,https://example.com/jobs/1,Main.pdf,\"Call 555 010 2020\"\n" +
		"2022-02-01,,,Beta Labs,Data Analyst,,,\n" +
		"Feb 3 2022,,,Beta Labs,Data Analyst,,,\n" +
		",,,,No Company,,,\n"
	liPositions = "Company Name,Title,Description,Location,Started On,Finished On\n" +
		"Acme Robotics,Backend Engineer,Built APIs,Remote,Jan 2020,Mar 2022\n" +
		"Old Co,Clerk,,,Jun 2010,Jun 2012\n"
	liEducation = "School Name,Start Date,End Date,Notes,Degree Name,Activities\n" +
		"State University,2008,2012,,\"Bachelor of Science, Biology\",\n" +
		"Lake College,2012,2014,,\"Master of Arts, History\",\n"
	liSkills = "Name\nGo\nSQL\nPottery\n"
)

func TestLinkedInPreviewAndApply(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	zipData := liZip(t, map[string]string{
		"Job Applications.csv": liApps, "Positions.csv": liPositions, "Education.csv": liEducation,
		"Skills.csv": liSkills, "Profile.csv": "First Name,Last Name\nInvented,Person\n", "Connections.csv": "a,b\n1,2\n",
	})

	// Without a profile the preview still works and says the apply needs one.
	rec := apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/preview", map[string]any{"data_base64": zipData})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	var pre struct {
		NeedsProfile bool             `json:"needs_profile"`
		Files        []map[string]any `json:"files"`
		Applications linkedInSection  `json:"applications"`
		Positions    linkedInSection  `json:"positions"`
		Education    linkedInSection  `json:"education"`
		Skills       linkedInSection  `json:"skills"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pre)
	if !pre.NeedsProfile {
		t.Error("needs_profile should be true with no profile")
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/apply", map[string]any{"data_base64": zipData, "sections": []string{"skills"}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("apply without profile: %d", rec.Code)
	}

	// A profile with one role and one skill that the export repeats.
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Lovelace", "skills": []string{"go"}})
	rec = apiJSON(t, s, http.MethodPost, "/v1/resume/experiences", map[string]any{
		"company_name": "ACME robotics", "job_title": "backend engineer", "start_date": "2020-01"})
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("seed experience: %d %s", rec.Code, rec.Body.String())
	}
	apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{
		"company_name": "Beta Labs", "position_title": "Data Analyst", "source": "manual"})

	rec = apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/preview", map[string]any{"data_base64": zipData})
	if rec.Code != http.StatusOK {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body.String())
	}
	pre.Applications, pre.Positions, pre.Education, pre.Skills = linkedInSection{}, linkedInSection{}, linkedInSection{}, linkedInSection{}
	_ = json.Unmarshal(rec.Body.Bytes(), &pre)
	// Acme is new; both Beta rows repeat the saved Beta job; the blank company is skipped.
	if a := pre.Applications; a.Found != 4 || a.New != 1 || a.Duplicate != 2 || a.Skipped != 1 {
		t.Errorf("applications: %+v", a)
	}
	if p := pre.Positions; p.Found != 2 || p.New != 1 || p.Duplicate != 1 {
		t.Errorf("positions: %+v", p)
	}
	if e := pre.Education; e.Found != 2 || e.New != 2 {
		t.Errorf("education: %+v", e)
	}
	if k := pre.Skills; k.Found != 3 || k.New != 2 || k.Duplicate != 1 {
		t.Errorf("skills: %+v", k)
	}
	if strings.Contains(rec.Body.String(), "me@example.com") || strings.Contains(rec.Body.String(), "555-010-2020") {
		t.Error("the preview carries contact details")
	}

	// Apply only applications and skills; nothing else is written.
	rec = apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/apply", map[string]any{
		"data_base64": zipData, "sections": []string{"applications", "skills"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	var done map[string]linkedInResult
	_ = json.Unmarshal(rec.Body.Bytes(), &done)
	if done["applications"].Imported != 1 || done["applications"].DuplicatesSkipped != 2 || done["skills"].Imported != 2 {
		t.Errorf("result: %+v", done)
	}
	if _, ok := done["positions"]; ok {
		t.Error("positions were reported though not chosen")
	}

	rec = apiJSON(t, s, http.MethodGet, "/v1/applications", nil)
	body := rec.Body.String()
	if !strings.Contains(body, "Acme Robotics") || !strings.Contains(body, `"Applied"`) || !strings.Contains(body, "2022-01-05") {
		t.Errorf("applications after import: %s", body)
	}
	if strings.Contains(body, "me@example.com") || strings.Contains(body, "555") {
		t.Errorf("contact details reached notes: %s", body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/resume", nil)
	var master struct {
		Experiences []map[string]any `json:"experiences"`
		Education   []map[string]any `json:"education"`
		Skills      []string         `json:"skills"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &master)
	if len(master.Experiences) != 1 || len(master.Education) != 0 || len(master.Skills) != 3 {
		t.Errorf("master after partial apply: %d roles, %d schools, skills %v", len(master.Experiences), len(master.Education), master.Skills)
	}

	// Applying everything again adds the roles and schools but nothing twice.
	rec = apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/apply", map[string]any{
		"data_base64": zipData, "sections": []string{"applications", "positions", "education", "skills"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("second apply: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &done)
	if done["applications"].Imported != 0 || done["positions"].Imported != 1 || done["education"].Imported != 2 || done["skills"].Imported != 0 {
		t.Errorf("second result: %+v", done)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/resume", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &master)
	if len(master.Experiences) != 2 || len(master.Education) != 2 {
		t.Errorf("master after full apply: %d roles, %d schools", len(master.Experiences), len(master.Education))
	}
	if master.Experiences[0]["company_name"] != "ACME robotics" || master.Experiences[0]["description"] != nil {
		t.Errorf("an existing role was changed: %v", master.Experiences[0])
	}
}

func TestLinkedInLooseCSVAndErrors(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	csv := base64.StdEncoding.EncodeToString([]byte("\ufeff" + liSkills))
	rec := apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/preview", map[string]any{"filename": "Skills.csv", "data_base64": csv})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Pottery"`) {
		t.Fatalf("loose csv: %d %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/preview", map[string]any{"files": []map[string]any{
		{"name": "Positions.csv", "data_base64": base64.StdEncoding.EncodeToString([]byte(liPositions))}}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Old Co") {
		t.Fatalf("files: %d %s", rec.Code, rec.Body.String())
	}
	for name, body := range map[string]map[string]any{
		"empty":     {},
		"not b64":   {"data_base64": "!!!"},
		"both":      {"data_base64": csv, "files": []map[string]any{{"name": "a.csv", "data_base64": csv}}},
		"traversal": {"data_base64": liZip(t, map[string]string{"../x.csv": "a,b\n"})},
		"no csv":    {"data_base64": liZip(t, map[string]string{"a.txt": "x"})},
	} {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/preview", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/apply", map[string]any{"data_base64": csv}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("apply with no sections: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/import/linkedin/apply", map[string]any{"data_base64": csv, "sections": []string{"nope"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("apply with bad section: %d", rec.Code)
	}
}
