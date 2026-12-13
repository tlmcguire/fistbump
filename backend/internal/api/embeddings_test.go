package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/db"
	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// newEmbedServer builds a server on a fresh database. With withModel it installs the catalog's
// embedding model as a sparse file, so Installed reports true without downloading anything.
func newEmbedServer(t *testing.T, withModel bool) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	modelID := ""
	if withModel {
		modelID = installEmbedModel(t, dir)
	}
	s := New(Config{DB: conn, Greenhouse: &fakeFetcher{}, Token: testToken, Version: "test", DataDir: dir})
	return s, modelID
}

func installEmbedModel(t *testing.T, dir string) string {
	t.Helper()
	for _, m := range ai.Catalog() {
		if !m.IsEmbedding() {
			continue
		}
		if err := os.MkdirAll(ai.ModelsDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(m.Path(dir))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(m.SizeBytes); err != nil {
			t.Fatal(err)
		}
		f.Close()
		return m.ID
	}
	t.Fatal("catalog has no embedding model")
	return ""
}

func TestNormalizeHelpers(t *testing.T) {
	if got := normalizeCompany("Acme Inc"); got != "acme" {
		t.Errorf("normalizeCompany(Acme Inc) = %q", got)
	}
	if got := normalizeCompany("  ACME, LLC "); got != "acme" {
		t.Errorf("normalizeCompany(ACME, LLC) = %q", got)
	}
	if got := normalizeTitle("Senior  Security Engineer!"); got != "senior security engineer" {
		t.Errorf("normalizeTitle = %q", got)
	}
	if got := wordOverlap("senior security engineer", "security analyst"); got != 0.5 {
		t.Errorf("wordOverlap = %v, want 0.5", got)
	}
	if got := wordOverlap("", "x"); got != 0 {
		t.Errorf("wordOverlap empty = %v, want 0", got)
	}
}

func TestSemanticDedupeMergesCrossSourceDuplicate(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	ctx := context.Background()
	// One cached vector for the normalized title; both copies hash to it.
	if err := s.store.EmbeddingPut(ctx, embedHash("title", normalizeTitle("Senior Security Engineer")), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	rows := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme Inc", PositionTitle: "Senior Security Engineer", ApplyURL: "https://boards.greenhouse.io/acme/jobs/1", DiscoverySource: "native"},
		{Source: "lever", Board: "acme", ExternalID: "x2", CompanyName: "Acme", PositionTitle: "senior security engineer", ApplyURL: "https://jobs.lever.co/acme/x2", DiscoverySource: "catalog"},
	}
	got := s.semanticDedupe(ctx, rows)
	if len(got) != 1 {
		t.Fatalf("merged = %d postings, want 1: %+v", len(got), got)
	}
	if got[0].Duplicates != 1 {
		t.Errorf("duplicates = %d, want 1", got[0].Duplicates)
	}
	if !slices.Contains(got[0].AlsoListedOn, "catalog") {
		t.Errorf("also_listed_on = %v, want catalog provenance", got[0].AlsoListedOn)
	}
}

func TestSemanticDedupeKeepsDistinctPostings(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	ctx := context.Background()
	// Same company, near titles, but vectors far apart: below the threshold, no merge.
	if err := s.store.EmbeddingPut(ctx, embedHash("title", "senior security engineer"), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.EmbeddingPut(ctx, embedHash("title", "senior security engineer london"), modelID, []float32{0, 1, 0}); err != nil {
		t.Fatal(err)
	}
	rows := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer"},
		{Source: "greenhouse", Board: "acme", ExternalID: "2", CompanyName: "Acme", PositionTitle: "Senior Security Engineer (London)"},
	}
	if got := s.semanticDedupe(ctx, rows); len(got) != 2 {
		t.Errorf("merged = %d postings, want both kept", len(got))
	}
	// Same title at different companies: the company gate alone keeps them apart.
	other := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Security Engineer"},
		{Source: "lever", Board: "globex", ExternalID: "9", CompanyName: "Globex", PositionTitle: "Security Engineer"},
	}
	if got := s.semanticDedupe(ctx, other); len(got) != 2 {
		t.Errorf("different companies merged into %d postings", len(got))
	}
}

func TestSemanticDedupeWithoutModelIsSilent(t *testing.T) {
	s, _ := newEmbedServer(t, false)
	rows := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Security Engineer"},
		{Source: "lever", Board: "acme", ExternalID: "2", CompanyName: "Acme", PositionTitle: "Security Engineer"},
	}
	if got := s.semanticDedupe(context.Background(), rows); len(got) != 2 {
		t.Errorf("no model: rows changed (%d)", len(got))
	}
}

func TestJobSimilarReturnsLocalMatches(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	ctx := context.Background()
	j1, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}
	j2, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	j3, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Globex", PositionTitle: "Barista", Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	// Identical jobs share a vector; the barista is orthogonal.
	if err := s.store.EmbeddingPut(ctx, embedHash("job", jobSimilarityText(j1)), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.EmbeddingPut(ctx, embedHash("job", jobSimilarityText(j2)), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.EmbeddingPut(ctx, embedHash("job", jobSimilarityText(j3)), modelID, []float32{0, 1, 0}); err != nil {
		t.Fatal(err)
	}
	rec := doAuth(t, s, "GET", "/v1/jobs/"+strconv.FormatInt(j1.ID, 10)+"/similar")
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	var body struct {
		Similar []similarJob `json:"similar"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Similar) != 2 || body.Similar[0].ID != j2.ID || body.Similar[0].Similarity != 1 {
		t.Errorf("similar = %+v, want %d first with similarity 1", body.Similar, j2.ID)
	}
	for _, sj := range body.Similar {
		if sj.ID == j1.ID {
			t.Error("the job itself must not appear in its own similar list")
		}
	}
}

func TestJobSimilarWithoutModel(t *testing.T) {
	s, _ := newEmbedServer(t, false)
	j, err := s.store.CreateJob(context.Background(), models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "pasted"})
	if err != nil {
		t.Fatal(err)
	}
	wantError(t, doAuth(t, s, "GET", "/v1/jobs/"+strconv.FormatInt(j.ID, 10)+"/similar"), 503, "ai_unavailable")
}
