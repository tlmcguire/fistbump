package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// boostOn turns the semantic ranking boost on for the server's settings.
func boostOn(t *testing.T, s *Server) {
	t.Helper()
	if err := s.putSetting(context.Background(), "search.semantic_boost", "on"); err != nil {
		t.Fatal(err)
	}
}

// seedVectors caches the query vector and the title vectors the tests compare against, so the
// deterministic scores come from fixed vectors and repeated runs are identical.
func seedVectors(t *testing.T, s *Server, modelID string, query string, titles map[string][]float32) {
	t.Helper()
	ctx := context.Background()
	if err := s.store.EmbeddingPut(ctx, embedHash("query", query), modelID, []float32{1, 0, 0}); err != nil {
		t.Fatal(err)
	}
	for title, vec := range titles {
		if err := s.store.EmbeddingPut(ctx, embedHash("title", normalizeTitle(title)), modelID, vec); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBoostOffLeavesResultsByteIdentical(t *testing.T) {
	s, _ := newEmbedServer(t, true) // model installed, boost left at its default (off)
	q := connectors.Query{Keywords: []string{"security"}}
	result := connectors.SearchResult{
		Matched: 2,
		Postings: []connectors.Posting{
			{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer", Score: 0.9},
			{Source: "greenhouse", Board: "globex", ExternalID: "2", CompanyName: "Globex", PositionTitle: "Barista", Score: 0.4},
		},
	}
	before, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	s.semanticBoost(context.Background(), q, &result)
	after, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("boost off changed the result:\nbefore %s\nafter  %s", before, after)
	}
}

func TestBoostOnScoresAndBlendsRelevancePage(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	boostOn(t, s)
	q := connectors.Query{Keywords: []string{"security"}}
	// Fixed vectors: the query matches "Senior Security Engineer" exactly and nothing else.
	seedVectors(t, s, modelID, "security", map[string][]float32{
		"Senior Security Engineer": {1, 0, 0}, // cosine 1
		"Barista":                  {0, 1, 0}, // cosine 0
	})
	result := connectors.SearchResult{
		Matched: 2,
		Postings: []connectors.Posting{
			// Deterministic order: Barista first (Score 0.9). The blend must move the
			// semantically strong posting ahead of it: 0.6*0.5 + 0.4*1 = 0.7 beats 0.6*0.9 = 0.54.
			{Source: "greenhouse", Board: "globex", ExternalID: "2", CompanyName: "Globex", PositionTitle: "Barista", Score: 0.9},
			{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer", Score: 0.5},
		},
	}
	s.semanticBoost(context.Background(), q, &result)
	if result.SemanticNote != "" {
		t.Errorf("note = %q, want none", result.SemanticNote)
	}
	first := result.Postings[0]
	if first.PositionTitle != "Senior Security Engineer" {
		t.Errorf("blend did not reorder: first = %q", first.PositionTitle)
	}
	if first.SemanticScore != 1 {
		t.Errorf("semantic_score = %v, want 1", first.SemanticScore)
	}
	if len(first.SemanticWhy) != 1 || first.SemanticWhy[0] != "security" {
		t.Errorf("semantic_why = %v, want [security]", first.SemanticWhy)
	}
	second := result.Postings[1]
	if second.PositionTitle != "Barista" || second.SemanticScore != 0 || len(second.SemanticWhy) != 0 {
		t.Errorf("barista row = %+v, want score 0 and no evidence", second)
	}
	// Running the same search again yields the same scores: the vectors are cached.
	again := connectors.SearchResult{Matched: 2, Postings: result.Postings}
	s.semanticBoost(context.Background(), q, &again)
	if again.Postings[0].SemanticScore != first.SemanticScore || again.Postings[1].SemanticScore != second.SemanticScore {
		t.Error("repeat run scored differently")
	}
}

func TestBoostOnKeepsUserSortAndStillScores(t *testing.T) {
	s, modelID := newEmbedServer(t, true)
	boostOn(t, s)
	q := connectors.Query{Keywords: []string{"security"}, Sort: connectors.SortPay}
	seedVectors(t, s, modelID, "security", map[string][]float32{
		"Senior Security Engineer": {1, 0, 0},
		"Barista":                  {0, 1, 0},
	})
	result := connectors.SearchResult{
		Matched: 2,
		Postings: []connectors.Posting{
			{Source: "greenhouse", Board: "globex", ExternalID: "2", CompanyName: "Globex", PositionTitle: "Barista", PayMax: 90000},
			{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer", PayMax: 60000},
		},
	}
	s.semanticBoost(context.Background(), q, &result)
	// A pay sort stands: the higher-paid posting stays first even though the other matches
	// semantically; the semantic score is shown next to it.
	if result.Postings[0].PositionTitle != "Barista" {
		t.Errorf("pay sort was overridden: first = %q", result.Postings[0].PositionTitle)
	}
	if result.Postings[1].SemanticScore != 1 {
		t.Errorf("semantic score missing on a sorted page: %+v", result.Postings[1])
	}
}

func TestBoostOnWithoutModelNotesAndRanksDeterministically(t *testing.T) {
	s, _ := newEmbedServer(t, false) // no embedding model installed
	boostOn(t, s)
	q := connectors.Query{Keywords: []string{"security"}}
	result := connectors.SearchResult{
		Matched: 1,
		Postings: []connectors.Posting{
			{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer", Score: 0.9},
		},
	}
	before, _ := json.Marshal(result.Postings)
	s.semanticBoost(context.Background(), q, &result)
	after, _ := json.Marshal(result.Postings)
	if string(before) != string(after) {
		t.Errorf("no-model path changed the postings:\nbefore %s\nafter  %s", before, after)
	}
	if !strings.Contains(result.SemanticNote, "embedding model") {
		t.Errorf("note = %q, want one that points at Settings", result.SemanticNote)
	}
}

func TestBoostOnEmbeddingFailureNotesAndRanksDeterministically(t *testing.T) {
	// The model file exists but no llama-server binary is available in the test environment,
	// so embedding fails: the search must still answer, deterministically, with a note.
	s, _ := newEmbedServer(t, true)
	boostOn(t, s)
	q := connectors.Query{Keywords: []string{"security"}}
	result := connectors.SearchResult{
		Matched: 1,
		Postings: []connectors.Posting{
			{Source: "greenhouse", Board: "acme", ExternalID: "1", CompanyName: "Acme", PositionTitle: "Senior Security Engineer", Score: 0.9},
		},
	}
	before, _ := json.Marshal(result.Postings)
	s.semanticBoost(context.Background(), q, &result)
	after, _ := json.Marshal(result.Postings)
	if string(before) != string(after) {
		t.Errorf("failure path changed the postings:\nbefore %s\nafter  %s", before, after)
	}
	if !strings.Contains(result.SemanticNote, "deterministically") {
		t.Errorf("note = %q, want the deterministic fallback note", result.SemanticNote)
	}
}

func TestSemanticRecallAddsCatalogListings(t *testing.T) {
	s, _ := newEmbedServer(t, false) // recall needs no embedding model, only the FTS index
	ctx := context.Background()
	imported := seedCatalogListing(t, s, "https://boards.acme.com/1", "Acme", "Senior Security Engineer", "Austin, TX", "On-site")
	seedCatalogListing(t, s, "https://boards.globex.com/2", "Globex", "Barista", "Dallas, TX", "On-site")
	q := connectors.Query{Keywords: []string{"security"}}
	got := s.semanticRecall(ctx, q, nil)
	if len(got) != 1 {
		t.Fatalf("recall = %+v, want the one security listing", got)
	}
	if got[0].Source != "catalog" || got[0].CatalogID != imported.ID || got[0].Identity != postingLinkIdentity("https://boards.acme.com/1") {
		t.Errorf("recall posting = %+v, want a catalog posting identified by its listing link", got[0])
	}
	// A listing already in the result set is not added again.
	dup := s.semanticRecall(ctx, q, got)
	if len(dup) != 0 {
		t.Errorf("recall re-added a known listing: %+v", dup)
	}
	// Hard gates still apply: a remote-only search drops the on-site listing.
	remote := q
	remote.WorkMode = connectors.WorkModeRemote
	if got := s.semanticRecall(ctx, remote, nil); len(got) != 0 {
		t.Errorf("remote search recalled %+v, want nothing", got)
	}
	// No keywords: no recall.
	if got := s.semanticRecall(ctx, connectors.Query{}, nil); len(got) != 0 {
		t.Errorf("keywordless recall = %+v, want nothing", got)
	}
}

func TestFtsMatchQuotesUserWords(t *testing.T) {
	if got := ftsMatch([]string{`say"what`, "or", ""}); got != `"say""what" OR "or"` {
		t.Errorf("ftsMatch = %q", got)
	}
	// The quoted expression must be valid FTS5 syntax: run it against the real index.
	s, _ := newEmbedServer(t, false)
	seedCatalogListing(t, s, "https://boards.acme.com/1", "Acme", "Senior Security Engineer", "Austin, TX", "On-site")
	if _, err := s.store.EnsureListingIndex(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.ListingIndexSearch(context.Background(), ftsMatch([]string{`say"what`, "security"}), 10); err != nil {
		t.Errorf("quoted match failed against FTS5: %v", err)
	}
}

func TestQueryTextJoinsKeywordsAndTitleExpression(t *testing.T) {
	q := connectors.Query{Keywords: []string{"security", " engineer"}, TitleExpression: "  analyst "}
	if got := queryText(q); got != "security engineer analyst" {
		t.Errorf("queryText = %q", got)
	}
	if got := queryText(connectors.Query{Location: "Austin"}); got != "" {
		t.Errorf("queryText without keywords = %q, want empty", got)
	}
}

// seedCatalogListing imports a catalog listing with a recent import time, so the FTS5 index
// keeps it.
func seedCatalogListing(t *testing.T, s *Server, url, company, title, location, mode string) store.CatalogListing {
	t.Helper()
	recent := time.Now().UTC().Add(-1 * time.Hour).Format("2006-01-02T15:04:05Z")
	l, err := s.store.ImportCatalogListing(context.Background(), store.CatalogListing{
		ListingURL: url, CompanyName: company, PositionTitle: title,
		Location: location, WorkMode: mode, ImportedAt: recent,
	})
	if err != nil {
		t.Fatal(err)
	}
	return l
}
