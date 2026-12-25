package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Items 125, 126, 128, 130, 132.

func TestDemoSeedAndClear(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	mkJobApp(t, s, "Seed", "Engineer")
	if rec := apiJSON(t, s, http.MethodPost, "/v1/demo/seed", nil); rec.Code != http.StatusCreated {
		t.Fatalf("seed: %d %s", rec.Code, rec.Body)
	}
	rec := apiJSON(t, s, http.MethodGet, "/v1/jobs", nil)
	if !strings.Contains(rec.Body.String(), "Demo Co") {
		t.Fatalf("demo jobs missing: %s", rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/demo/clear", nil)
	var res struct {
		Removed int `json:"removed"`
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if res.Removed != 2 {
		t.Fatalf("clear: %+v", res)
	}
}

// A fresh install has no profile yet, and the button can be pressed twice.
func TestDemoSeedOnFreshInstall(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	for i := 0; i < 2; i++ {
		if rec := apiJSON(t, s, http.MethodPost, "/v1/demo/seed", nil); rec.Code != http.StatusCreated {
			t.Fatalf("seed %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := apiJSON(t, s, http.MethodPost, "/v1/demo/clear", nil)
	if !strings.Contains(rec.Body.String(), `"removed":2`) {
		t.Fatalf("clear: %s", rec.Body)
	}
}

func TestBatchQueueDecide(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	jobID, _ := mkJobApp(t, s, "Acme", "Backend Engineer")
	rec := apiJSON(t, s, http.MethodPost, "/v1/batch-queue", map[string]any{"job_ids": []int64{jobID}, "kind": "fit"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("queue: %d %s", rec.Code, rec.Body)
	}
	var created struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	json.Unmarshal(rec.Body.Bytes(), &created)
	if len(created.Items) != 1 {
		t.Fatalf("items: %+v", created)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/batch-queue/"+strconv.FormatInt(created.Items[0].ID, 10)+"/decide", map[string]any{"decision": "accept"}); rec.Code != 200 {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body)
	}
}

// Recent writes live in the write-ahead log, so the copy is opened and its rows counted.
func TestBackupSyncCopiesDatabase(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	mkJobApp(t, s, "Acme", "Backend Engineer")
	dir := t.TempDir()
	var last struct{ File, Export string }
	for i := 0; i < 2; i++ {
		rec := apiJSON(t, s, http.MethodPost, "/v1/backup/sync", map[string]any{"folder": dir})
		if rec.Code != 200 {
			t.Fatalf("sync: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &last); err != nil {
			t.Fatal(err)
		}
	}
	// The second sync never overwrites the first: two snapshots and two exports.
	if files, _ := os.ReadDir(dir); len(files) != 4 {
		t.Fatalf("backup files: %v", files)
	}
	conn, err := sql.Open("sqlite", last.File)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM jobs`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("jobs in the copy: %d %v", n, err)
	}
	export, err := os.ReadFile(last.Export)
	if err != nil || !strings.Contains(string(export), "Backend Engineer") {
		t.Fatalf("export: %v", err)
	}
}

func TestConceptTracks(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodPost, "/v1/tracks", map[string]any{"name": "Backend", "search_ids": []int64{1, 2}})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/tracks", nil); !strings.Contains(rec.Body.String(), "Backend") {
		t.Fatalf("list: %s", rec.Body)
	}
}

func TestResumeLayoutsAndTemplateExport(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	mkJobApp(t, s, "Acme", "Backend Engineer")
	if rec := apiJSON(t, s, http.MethodGet, "/v1/resume/layouts", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "ats_safe") {
		t.Fatalf("layouts: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/resume/layouts", map[string]any{"name": "My ATS", "ats_safe": true, "sections": []string{"Experience"}}); rec.Code != http.StatusCreated {
		t.Fatalf("layout create: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/resume/export", map[string]any{"format": "md", "template": "ats-compact"}); rec.Code != 200 {
		t.Fatalf("template export: %d %s", rec.Code, rec.Body)
	}
	_ = filepath.Join
}
