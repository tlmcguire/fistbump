package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// Item 52: career tracks scope saved resumes and the tailoring library; existing data lands in the
// default track and nothing is lost when a track is deleted.
func TestCareerTracks(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	apiJSON(t, s, http.MethodPut, "/v1/resume/profile", map[string]any{"full_name": "Ada Okafor", "skills": []string{"go"}})

	// a resume saved before tracks existed (no track_id) lands in the default track
	rec := apiJSON(t, s, http.MethodPost, "/v1/resumes", map[string]any{"version_label": "Old master", "from_master": true})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"track_id":1`) {
		t.Fatalf("default track: %d %s", rec.Code, rec.Body)
	}

	// a new track saves the current master as its first version
	rec = apiJSON(t, s, http.MethodPost, "/v1/career-tracks", map[string]any{"name": "Platform lead"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create track: %d %s", rec.Code, rec.Body)
	}
	var track struct {
		ID          int64 `json:"id"`
		ResumeCount int   `json:"resume_count"`
	}
	json.Unmarshal(rec.Body.Bytes(), &track)
	if track.ID < 2 || track.ResumeCount != 1 {
		t.Fatalf("track = %s", rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/career-tracks", map[string]any{"name": "platform LEAD"}); rec.Code != http.StatusConflict {
		t.Errorf("duplicate name: %d", rec.Code)
	}

	list := func(q string) []struct {
		ID           int64  `json:"id"`
		VersionLabel string `json:"version_label"`
		TrackID      int64  `json:"track_id"`
	} {
		rec := apiJSON(t, s, http.MethodGet, "/v1/resumes"+q, nil)
		var out []struct {
			ID           int64  `json:"id"`
			VersionLabel string `json:"version_label"`
			TrackID      int64  `json:"track_id"`
		}
		json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	tid := strconv.FormatInt(track.ID, 10)
	if got := list("?track=" + tid); len(got) != 1 || got[0].VersionLabel != "Platform lead master" {
		t.Errorf("track list = %+v", got)
	}
	if got := list("?track=1"); len(got) != 1 || got[0].VersionLabel != "Old master" {
		t.Errorf("default track list = %+v", got)
	}
	if got := list(""); len(got) != 2 {
		t.Errorf("unfiltered list = %+v", got)
	}

	// a version saved into the track, and a bad track id refused
	if rec := apiJSON(t, s, http.MethodPost, "/v1/resumes", map[string]any{"version_label": "v2", "from_master": true, "track_id": track.ID}); rec.Code != http.StatusCreated {
		t.Errorf("save into track: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/resumes", map[string]any{"version_label": "v3", "from_master": true, "track_id": 99}); rec.Code != 422 {
		t.Errorf("unknown track: %d %s", rec.Code, rec.Body)
	}

	// the library follows the track of each tailored resume's base
	mkJob := func(title string) int64 {
		rec := apiJSON(t, s, http.MethodPost, "/v1/jobs", map[string]any{"company_name": "Acme", "position_title": title, "source": "pasted", "raw_text": "Go"})
		var j struct{ ID int64 }
		json.Unmarshal(rec.Body.Bytes(), &j)
		return j.ID
	}
	trackResume := list("?track=" + tid)[0].ID
	trackJob, mainJob := mkJob("Platform"), mkJob("Backend")
	if rec := apiJSON(t, s, http.MethodPost, "/v1/tailored-resumes", map[string]any{"job_id": trackJob, "base_resume_id": trackResume}); rec.Code != http.StatusCreated {
		t.Fatalf("tailor in track: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/tailored-resumes", map[string]any{"job_id": mainJob}); rec.Code != http.StatusCreated {
		t.Fatalf("tailor on master: %d %s", rec.Code, rec.Body)
	}
	lib := func(q string) string {
		return apiJSON(t, s, http.MethodGet, "/v1/tailored-library"+q, nil).Body.String()
	}
	if got := lib("?track=" + tid); !strings.Contains(got, "Platform") || strings.Contains(got, "Backend") {
		t.Errorf("track library = %s", got)
	}
	if got := lib("?track=1"); !strings.Contains(got, "Backend") || strings.Contains(got, "Platform") {
		t.Errorf("default library = %s", got)
	}
	if got := lib(""); !strings.Contains(got, "Backend") || !strings.Contains(got, "Platform") {
		t.Errorf("unfiltered library = %s", got)
	}

	// deleting a track keeps its resumes (they move to the default); the default cannot be removed
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/career-tracks/1", nil); rec.Code != http.StatusConflict {
		t.Errorf("delete default: %d", rec.Code)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/career-tracks/"+tid, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete track: %d", rec.Code)
	}
	if got := list("?track=1"); len(got) != 3 {
		t.Errorf("after delete the default track has %d resumes, want 3", len(got))
	}
}
