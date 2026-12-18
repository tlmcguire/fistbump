package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

// Item 45: a relevance vote is stored locally, stamped on the results of the next search, and
// moves the ranking without hiding anything. The vote never reaches a provider; the store and
// the ranking are all it talks to.

func votedSearchServer(t *testing.T) (*Server, *fakeSearcher) {
	t.Helper()
	f := &fakeSearcher{result: connectors.SearchResult{
		Postings: []connectors.Posting{
			{Source: "greenhouse", Board: "acme", ExternalID: "1", PositionTitle: "Data Engineer", Location: "Boston"},
			{Source: "greenhouse", Board: "acme", ExternalID: "2", PositionTitle: "Data Engineer", Location: "Boston"},
		},
		BoardsSearched: 1,
	}}
	return newSearchServer(t, f), f
}

func searchOrder(t *testing.T, s *Server) []connectors.Posting {
	t.Helper()
	rec := postFetch(t, s, `{"query":{"keywords":["data engineer"]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var result connectors.SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Postings
}

func TestSearchFeedbackVoteChangesNextSearchOrder(t *testing.T) {
	s, _ := votedSearchServer(t)

	// The first run: no votes, the order the ranking produced, no vote stamped.
	posts := searchOrder(t, s)
	if len(posts) != 2 || posts[0].ExternalID != "1" || posts[1].ExternalID != "2" {
		t.Fatalf("first run order wrong: %+v", posts)
	}
	if posts[0].VoteKey != "greenhouse/acme/1" {
		t.Errorf("vote key = %q, want greenhouse/acme/1", posts[0].VoteKey)
	}
	if posts[0].Vote != 0 {
		t.Errorf("vote = %d, want 0 before any vote", posts[0].Vote)
	}

	// Vote the second listing up.
	rec := call(t, s, "POST", "/v1/search/feedback", `{"key":"greenhouse/acme/2","polarity":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}

	// The next run of the same search: the voted listing leads, and both are still there.
	posts = searchOrder(t, s)
	if len(posts) != 2 {
		t.Fatalf("a vote must never remove a listing, got %d", len(posts))
	}
	if posts[0].ExternalID != "2" || posts[1].ExternalID != "1" {
		t.Errorf("order = %v/%v, want the voted listing first", posts[0].ExternalID, posts[1].ExternalID)
	}
	if posts[0].Vote != 1 {
		t.Errorf("voted listing carries vote = %d, want 1", posts[0].Vote)
	}
	if posts[1].Vote != 0 {
		t.Errorf("unvoted listing carries vote = %d, want 0", posts[1].Vote)
	}

	// Clearing the vote undoes the change: the listing ranks as if never voted on.
	rec = call(t, s, "POST", "/v1/search/feedback", `{"key":"greenhouse/acme/2","polarity":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want 200: %s", rec.Code, rec.Body)
	}
	posts = searchOrder(t, s)
	if posts[0].ExternalID != "1" || posts[1].ExternalID != "2" {
		t.Errorf("order after clearing = %v/%v, want the original order back", posts[0].ExternalID, posts[1].ExternalID)
	}
}

func TestSearchFeedbackDownVoteSinksListing(t *testing.T) {
	s, _ := votedSearchServer(t)
	rec := call(t, s, "POST", "/v1/search/feedback", `{"key":"greenhouse/acme/1","polarity":-1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	posts := searchOrder(t, s)
	if len(posts) != 2 {
		t.Fatalf("a vote must never remove a listing, got %d", len(posts))
	}
	if posts[0].ExternalID != "2" || posts[1].ExternalID != "1" {
		t.Errorf("order = %v/%v, want the downvoted listing last", posts[0].ExternalID, posts[1].ExternalID)
	}
}

func TestSearchFeedbackRejectsBadInput(t *testing.T) {
	s, _ := votedSearchServer(t)
	for name, body := range map[string]string{
		"empty key":     `{"key":"","polarity":1}`,
		"missing key":   `{"polarity":1}`,
		"bad polarity":  `{"key":"greenhouse/acme/1","polarity":7}`,
		"unknown field": `{"key":"greenhouse/acme/1","polarity":1,"nope":true}`,
	} {
		rec := call(t, s, "POST", "/v1/search/feedback", body)
		if rec.Code == http.StatusOK {
			t.Errorf("%s: accepted with %d", name, rec.Code)
		}
	}
	got, err := s.store.SearchFeedback(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("rejected votes were stored: %v", got)
	}
}

// The custom-ATS path ranks in finishCustom and pages there too, so the vote bump must happen
// before the page is taken: a voted-up listing can reach page one on the next run.
func TestFinishCustomAppliesVotesBeforePaging(t *testing.T) {
	posts := []connectors.Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1"},
		{Source: "greenhouse", Board: "acme", ExternalID: "2"},
		{Source: "greenhouse", Board: "acme", ExternalID: "3"},
	}
	q := connectors.Query{Limit: 10, Votes: map[string]int{"greenhouse/acme/3": 1, "greenhouse/acme/1": -1}}
	result := connectors.SearchResult{}
	finishCustom(context.Background(), &result, posts, q, nil)
	if len(result.Postings) != 3 {
		t.Fatalf("votes removed a posting: %d", len(result.Postings))
	}
	if result.Postings[0].ExternalID != "3" || result.Postings[2].ExternalID != "1" {
		t.Errorf("order = %v, want [3 2 1]", []string{result.Postings[0].ExternalID, result.Postings[1].ExternalID, result.Postings[2].ExternalID})
	}

	// A newest search is not a relevance search: votes leave its order alone.
	newest := connectors.Query{Sort: connectors.SortNewest, Limit: 10, Votes: q.Votes}
	plain := connectors.SearchResult{}
	finishCustom(context.Background(), &plain, posts, newest, nil)
	if plain.Postings[0].ExternalID != "1" || plain.Postings[2].ExternalID != "3" {
		t.Error("a newest search must ignore votes")
	}
}
