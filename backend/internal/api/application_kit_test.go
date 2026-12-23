package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func readKit(t *testing.T, data []byte) (map[string]string, []string) {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	var order []string
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		r.Close()
		files[f.Name] = string(b)
		order = append(order, f.Name)
	}
	return files, order
}

func str(s string) *string { return &s }

func fullKitInput() kitInput {
	return kitInput{
		Application: models.Application{Status: "Applied", DateApplied: str("2026-12-01"), Notes: str("Referred by Sam"), CreatedAt: "2026-11-30 10:00:00"},
		Job: models.Job{CompanyName: "Acme", PositionTitle: "Data Analyst", ListingURL: str("https://acme.example/jobs/1"),
			RawText: str("Analyze things."), CreatedAt: "2026-11-29 08:00:00"},
		Events:       []models.ApplicationEvent{{Kind: "status", Detail: "Saved → Applied", CreatedAt: "2026-12-01 09:00:00"}},
		ResumeText:   "# Ada\n\nSQL",
		ResumeSource: "tailored for this job",
		ResumePDF:    []byte("%PDF-fake"),
		CoverLetter:  &models.ApplicationDraft{ID: 3, Kind: "cover_letter", Content: "Dear team"},
	}
}

func TestBuildKitAllParts(t *testing.T) {
	data, err := buildKit(fullKitInput())
	if err != nil {
		t.Fatal(err)
	}
	files, order := readKit(t, data)
	const dir = "Acme - Data Analyst - Application kit/"
	want := []string{"resume.pdf", "resume.txt", "cover-letter.txt", "posting.txt", "notes.md", "README.txt"}
	if len(order) != len(want) {
		t.Fatalf("entries = %v", order)
	}
	for i, name := range want {
		if order[i] != dir+name {
			t.Errorf("entry %d = %q, want %q", i, order[i], dir+name)
		}
	}
	posting := files[dir+"posting.txt"]
	for _, s := range []string{"Title: Data Analyst", "Company: Acme", "URL: https://acme.example/jobs/1", "Captured: 2026-11-29", "Analyze things."} {
		if !strings.Contains(posting, s) {
			t.Errorf("posting.txt lacks %q: %s", s, posting)
		}
	}
	notes := files[dir+"notes.md"]
	for _, s := range []string{"Referred by Sam", "Saved → Applied", "2026-12-01", "Stage: Applied"} {
		if !strings.Contains(notes, s) {
			t.Errorf("notes.md lacks %q: %s", s, notes)
		}
	}
	if files[dir+"cover-letter.txt"] != "Dear team\n" || !strings.Contains(files[dir+"resume.txt"], "SQL") {
		t.Error("cover letter or resume text wrong")
	}
	if strings.Contains(files[dir+"README.txt"], "Not included") {
		t.Errorf("README lists missing parts for a full kit: %s", files[dir+"README.txt"])
	}
}

func TestBuildKitDeterministic(t *testing.T) {
	a, _ := buildKit(fullKitInput())
	b, _ := buildKit(fullKitInput())
	if !bytes.Equal(a, b) {
		t.Fatal("equal input gave different archives")
	}
}

func TestBuildKitMissingParts(t *testing.T) {
	data, err := buildKit(kitInput{Job: models.Job{CompanyName: "Acme", PositionTitle: "Analyst"}})
	if err != nil {
		t.Fatal(err)
	}
	files, order := readKit(t, data)
	if len(order) != 2 { // notes.md and README.txt
		t.Fatalf("entries = %v", order)
	}
	readme := files["Acme - Analyst - Application kit/README.txt"]
	for _, s := range []string{"Not included", "resume.pdf and resume.txt", "cover-letter.txt", "posting.txt"} {
		if !strings.Contains(readme, s) {
			t.Errorf("README lacks %q: %s", s, readme)
		}
	}
	// A failed PDF keeps the text and says so.
	in := fullKitInput()
	in.ResumePDF = nil
	data, _ = buildKit(in)
	files, _ = readKit(t, data)
	if _, ok := files["Acme - Data Analyst - Application kit/resume.txt"]; !ok ||
		!strings.Contains(files["Acme - Data Analyst - Application kit/README.txt"], "resume.pdf: the PDF could not be made") {
		t.Error("PDF failure was not listed")
	}
}

func TestBuildKitHostileNames(t *testing.T) {
	for _, company := range []string{"../../etc/passwd", `..\..\evil`, "..", "C:\\Windows", "a\x00b/../c", "/abs", "CON:*?\"<>|"} {
		in := fullKitInput()
		in.Job.CompanyName = company
		in.Job.PositionTitle = "../x"
		data, err := buildKit(in)
		if err != nil {
			t.Fatalf("%q: %v", company, err)
		}
		_, order := readKit(t, data)
		for _, name := range order {
			if !kitEntryName(name) || strings.Count(name, "/") != 1 {
				t.Errorf("%q gave unsafe entry %q", company, name)
			}
		}
	}
	for _, bad := range []string{"", "/a", "../a", "a/../b", "a/./b", `a\b`, "C:/a", "a//b", "a\x00"} {
		if kitEntryName(bad) {
			t.Errorf("kitEntryName(%q) accepted", bad)
		}
	}
}

func TestBuildKitSizeCap(t *testing.T) {
	in := fullKitInput()
	in.Job.RawText = str(strings.Repeat("x", kitMaxBytes+1))
	if _, err := buildKit(in); !errors.Is(err, errKitTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplicationKitEndpoint(t *testing.T) {
	s := newExportServer(t, fakePDF)
	tid := seedTailored(t, s, "Ada Lovelace", "Acme/../Corp", "Data Analyst")
	tailored, _ := s.store.GetTailored(context.Background(), mustInt(t, tid))
	if _, err := s.store.CreateDraft(context.Background(), tailored.JobID, "cover_letter", "Cover letter", "Old letter"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.CreateDraft(context.Background(), tailored.JobID, "cover_letter", "Cover letter", "Newest letter"); err != nil {
		t.Fatal(err)
	}
	app := expect(t, call(t, s, "POST", "/v1/applications",
		fmt.Sprintf(`{"job_id":%d,"tailored_resume_id":%s,"notes":"call Sam"}`, tailored.JobID, tid)), 201)
	path := fmt.Sprintf("/v1/applications/%.0f/kit", app["id"])

	rec := call(t, s, "GET", path, "")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/zip" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("status %d headers %v", rec.Code, rec.Header())
	}
	files, order := readKit(t, rec.Body.Bytes())
	if len(order) != 6 {
		t.Fatalf("entries = %v", order)
	}
	var dir string
	for name := range files {
		dir = name[:strings.Index(name, "/")+1]
	}
	if !strings.HasPrefix(files[dir+"resume.pdf"], pdfMagic) || files[dir+"cover-letter.txt"] != "Newest letter\n" ||
		!strings.Contains(files[dir+"notes.md"], "call Sam") {
		t.Fatalf("wrong content: %v", files)
	}
	// No settings or secrets leak into the kit.
	for name, body := range files {
		if strings.Contains(strings.ToLower(body), "token") || strings.Contains(body, testToken) {
			t.Errorf("%s mentions a token", name)
		}
	}
	events := call(t, s, "GET", strings.TrimSuffix(path, "/kit")+"/events", "")
	if !strings.Contains(events.Body.String(), `"kit_exported"`) {
		t.Fatalf("no kit_exported event: %s", events.Body)
	}
	if call(t, s, "GET", "/v1/applications/99999/kit", "").Code != 404 {
		t.Error("unknown application should be 404")
	}
}

func mustInt(t *testing.T, s string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscan(s, &n); err != nil {
		t.Fatal(err)
	}
	return n
}
