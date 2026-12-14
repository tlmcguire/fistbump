package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/db"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// newSemanticAgentServer builds a search server with an embedding model installed and a fake
// searcher that returns the given postings.
func newSemanticAgentServer(t *testing.T, postings []connectors.Posting, withModel bool) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(dir + "/test.db")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	modelID := ""
	if withModel {
		modelID = installEmbedModel(t, dir)
	}
	f := &fakeSearcher{result: connectors.SearchResult{Postings: postings}}
	s := New(Config{DB: conn, Greenhouse: &fakeFetcher{}, Searcher: f, Token: testToken, Version: "test", DataDir: dir})
	return s, modelID
}

func agentRequest(t *testing.T, s *Server, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/agent/semantic-search", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Fistbump-Instance", "test-instance")
	rec := httptest.NewRecorder()
	s.agentHandler("test-instance").ServeHTTP(rec, req)
	return rec
}

func createAgent(t *testing.T, s *Server, scopes []string) string {
	t.Helper()
	rec := apiJSON(t, s, http.MethodPost, "/v1/agent-connections",
		map[string]any{"name": "Semantic client", "mode": "search", "scopes": scopes})
	var out struct {
		store.AgentConnection
		Token string `json:"token"`
	}
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Token == "" {
		t.Fatalf("create connection: %d %s", rec.Code, rec.Body)
	}
	return out.Token
}

func TestAgentSemanticSearchRequiresScopeAndScores(t *testing.T) {
	postings := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer"},
		{Source: "greenhouse", Board: "acme", ExternalID: "2", CompanyName: "Acme", PositionTitle: "Barista"},
	}
	s, modelID := newSemanticAgentServer(t, postings, true)
	seedVectors(t, s, modelID, "security", map[string][]float32{
		"Senior Security Engineer": {1, 0, 0},
		"Barista":                  {0, 1, 0},
	})
	body := `{"keywords":["security"],"boards":["acme"]}`

	// Without the scope: denied.
	plain := createAgent(t, s, []string{"jobs"})
	if rec := agentRequest(t, s, plain, body); rec.Code != http.StatusForbidden {
		t.Errorf("no scope: want 403, got %d %s", rec.Code, rec.Body)
	}
	// With the scope: scored.
	token := createAgent(t, s, []string{"semantic_search"})
	rec := agentRequest(t, s, token, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("with scope: want 200, got %d %s", rec.Code, rec.Body)
	}
	var got connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Postings) != 2 {
		t.Fatalf("postings = %d, want 2", len(got.Postings))
	}
	for _, p := range got.Postings {
		if p.PositionTitle == "Senior Security Engineer" && p.SemanticScore != 1 {
			t.Errorf("semantic score = %v, want 1", p.SemanticScore)
		}
		if p.PositionTitle == "Senior Security Engineer" && len(p.SemanticWhy) != 1 {
			t.Errorf("semantic_why = %v, want [security]", p.SemanticWhy)
		}
	}
}

func TestAgentSemanticSearchWithoutModel(t *testing.T) {
	s, _ := newSemanticAgentServer(t, nil, false)
	token := createAgent(t, s, []string{"semantic_search"})
	rec := agentRequest(t, s, token, `{"keywords":["security"],"boards":["acme"]}`)
	wantError(t, rec, http.StatusServiceUnavailable, "ai_unavailable")
}

// scheduleWith runs the saved-search schedule lifecycle the shortlist applies through: a saved
// search, a schedule, and one completed check with the given result snapshot.
func scheduleWith(t *testing.T, s *Server, result connectors.SearchResult) int64 {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	saved, err := s.store.CreateSavedSearch(ctx, "Security roles", `{"search-source":"catalog"}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.SetSavedSearchSchedule(ctx, saved.ID, 24, now); err != nil {
		t.Fatal(err)
	}
	claim, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, now, snapshot, "", 0); err != nil {
		t.Fatal(err)
	}
	return saved.ID
}

func TestShortlistSemanticRuleFiltering(t *testing.T) {
	s, _ := newEmbedServer(t, true)
	result := connectors.SearchResult{Postings: []connectors.Posting{
		{Identity: "strong", PositionTitle: "Security Engineer", SemanticScore: 0.8},
		{Identity: "weak", PositionTitle: "Security Engineer", SemanticScore: 0.3},
		{Identity: "none", PositionTitle: "Barista"},
	}}
	id := scheduleWith(t, s, result)
	path := "/v1/saved-searches/" + strconv.FormatInt(id, 10) + "/shortlist"

	// Preview: only the posting at or above the threshold is an addition.
	rec := apiJSON(t, s, http.MethodPost, path+"/preview", store.SearchShortlistRule{MinimumSemanticFit: 50})
	var preview store.SearchShortlistPreview
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &preview) != nil ||
		len(preview.Additions) != 1 || preview.Additions[0].Identity != "strong" || preview.Excluded != 2 {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	// Out of range is rejected.
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": store.SearchShortlistRule{MinimumSemanticFit: 101}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("out-of-range rule: want 422, got %d", rec.Code)
	}
	// With a model the rule saves, and the server owns the version.
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": store.SearchShortlistRule{MinimumSemanticFit: 50}}); rec.Code != http.StatusOK {
		t.Fatalf("rule save: %d %s", rec.Code, rec.Body)
	}
	rule, err := s.store.SearchShortlistRule(context.Background(), id)
	if err != nil || rule == nil || rule.Version != 1 || rule.MinimumSemanticFit != 50 {
		t.Fatalf("stored rule: %+v %v", rule, err)
	}
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": store.SearchShortlistRule{MinimumSemanticFit: 50}}); rec.Code != http.StatusOK {
		t.Fatalf("second rule save: %d", rec.Code)
	}
	rule, _ = s.store.SearchShortlistRule(context.Background(), id)
	if rule.Version != 2 {
		t.Errorf("version after second save = %d, want 2", rule.Version)
	}
}

func TestShortlistSemanticRuleNeedsModel(t *testing.T) {
	s, _ := newEmbedServer(t, false) // no embedding model
	id := scheduleWith(t, s, connectors.SearchResult{Postings: []connectors.Posting{{Identity: "x"}}})
	path := "/v1/saved-searches/" + strconv.FormatInt(id, 10) + "/shortlist"
	rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": store.SearchShortlistRule{MinimumSemanticFit: 50}})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("rule without a model: want 422, got %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "embedding model") {
		t.Errorf("message = %s, want one that names the embedding model", rec.Body)
	}
}

func TestShortlistMatchedBy(t *testing.T) {
	s, _ := newEmbedServer(t, true)
	result := connectors.SearchResult{Postings: []connectors.Posting{
		{Identity: "both", PositionTitle: "Security Engineer", Fit: &connectors.Fit{Percent: 80}, SemanticScore: 0.9, PayMin: 90000},
	}}
	id := scheduleWith(t, s, connectors.SearchResult{Postings: nil}) // start empty
	path := "/v1/saved-searches/" + strconv.FormatInt(id, 10) + "/shortlist"
	if rec := apiJSON(t, s, http.MethodPut, path+"/rule", map[string]any{"rule": store.SearchShortlistRule{MinimumFit: 70, MinimumSemanticFit: 50, MinimumPay: 75000}}); rec.Code != http.StatusOK {
		t.Fatalf("rule save: %d %s", rec.Code, rec.Body)
	}
	// Run a second completed check carrying the postings; the rule adds them.
	ctx := context.Background()
	now := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	claim, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, _ := json.Marshal(result)
	if err := s.store.FinishSavedSearchSchedule(ctx, claim, now, snapshot, "", 0); err != nil {
		t.Fatal(err)
	}
	entries, err := s.store.SearchShortlist(ctx, id)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries: %+v %v", entries, err)
	}
	// Margins: fit 80-70=10, semantic 90-50=40, pay 90000-75000=15000. The fit margin is
	// smallest, so the fit score is what produced the entry.
	if entries[0].MatchedBy != "fit:80" {
		t.Errorf("matched_by = %q, want fit:80", entries[0].MatchedBy)
	}
}

func TestJobSemanticRelated(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	ctx := context.Background()
	profile, err := s.store.UpsertProfile(ctx, models.Profile{FullName: "Ada Lovelace", Summary: strPtr("Security engineer with Python skills")})
	if err != nil {
		t.Fatal(err)
	}
	_ = profile
	job, err := s.store.CreateJob(ctx, models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "manual", RawText: strPtr("Hiring a senior security engineer to protect our systems.")})
	if err != nil {
		t.Fatal(err)
	}
	// Fixed vectors: the job text matches the profile section exactly and the skill list not at all.
	if err := s.store.EmbeddingPut(ctx, embedHash("jobdesc", "Hiring a senior security engineer to protect our systems."), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.EmbeddingPut(ctx, embedHash("section", "Security engineer with Python skills"), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.store.EmbeddingPut(ctx, embedHash("section", "Python"), modelID, []float32{0, 1, 0}); err != nil {
		t.Fatal(err)
	}
	rec := doAuth(t, s, "GET", "/v1/jobs/"+strconv.FormatInt(job.ID, 10)+"/semantic-related")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body)
	}
	var body struct {
		Related []semanticRelatedSection `json:"related"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Related) != 1 || body.Related[0].Section != "Profile" || body.Related[0].Score != 1 {
		t.Errorf("related = %+v, want the profile section at score 1", body.Related)
	}
}

func TestJobSemanticRelatedWithoutModelOrProfile(t *testing.T) {
	s, _ := newEmbedServer(t, false)
	job, err := s.store.CreateJob(context.Background(), models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "manual", RawText: strPtr("text")})
	if err != nil {
		t.Fatal(err)
	}
	wantError(t, doAuth(t, s, "GET", "/v1/jobs/"+strconv.FormatInt(job.ID, 10)+"/semantic-related"), 503, "ai_unavailable")

	s2, _ := newEmbedServer(t, true) // model but no profile
	job2, err := s2.store.CreateJob(context.Background(), models.Job{CompanyName: "Acme", PositionTitle: "Security Engineer", Source: "manual", RawText: strPtr("text")})
	if err != nil {
		t.Fatal(err)
	}
	wantError(t, doAuth(t, s2, "GET", "/v1/jobs/"+strconv.FormatInt(job2.ID, 10)+"/semantic-related"), 409, "conflict")
}

func strPtr(s string) *string { return &s }
