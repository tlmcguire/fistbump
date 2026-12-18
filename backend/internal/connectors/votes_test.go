package connectors

import "testing"

// Item 45: a vote key is the listing's stable identity, and applying votes only moves postings.
// Nothing here touches the network or a model; both are pure functions over the posting fields.

func TestVoteKeyIsStableAndDeterministic(t *testing.T) {
	p := Posting{Source: "greenhouse", Board: "acme", ExternalID: "123"}
	if got := VoteKey(p); got != "greenhouse/acme/123" {
		t.Errorf("VoteKey = %q, want greenhouse/acme/123", got)
	}
	// The same posting always yields the same key, wherever the ranking or the vote is stored.
	if VoteKey(p) != VoteKey(p) {
		t.Error("VoteKey must be deterministic")
	}
	// Postings without connector fields fall back to their links.
	if got := VoteKey(Posting{ListingURL: "https://example.com/job/1"}); got != "https://example.com/job/1" {
		t.Errorf("fallback VoteKey = %q", got)
	}
	if got := VoteKey(Posting{ApplyURL: "https://example.com/apply/1"}); got != "https://example.com/apply/1" {
		t.Errorf("apply fallback VoteKey = %q", got)
	}
}

func TestApplyVotesMovesWithoutRemoving(t *testing.T) {
	posts := []Posting{
		{Source: "greenhouse", Board: "acme", ExternalID: "1"},
		{Source: "greenhouse", Board: "acme", ExternalID: "2"},
		{Source: "greenhouse", Board: "acme", ExternalID: "3"},
	}
	votes := map[string]int{VoteKey(posts[2]): 1, VoteKey(posts[0]): -1}

	out := ApplyVotes(posts, votes)
	if len(out) != 3 {
		t.Fatalf("votes removed a posting: %d", len(out))
	}
	order := []string{out[0].ExternalID, out[1].ExternalID, out[2].ExternalID}
	if order[0] != "3" || order[1] != "2" || order[2] != "1" {
		t.Errorf("order = %v, want [3 2 1]", order)
	}

	// Running it again changes nothing: the bump is stable across runs.
	again := ApplyVotes(out, votes)
	if again[0].ExternalID != "3" || again[2].ExternalID != "1" {
		t.Error("ApplyVotes must be stable across runs")
	}

	// No votes means the order is untouched.
	same := ApplyVotes(posts, nil)
	if same[0].ExternalID != "1" || same[2].ExternalID != "3" {
		t.Error("nil votes must not reorder")
	}

	// The input slice is never modified.
	if posts[0].ExternalID != "1" || posts[2].ExternalID != "3" {
		t.Error("ApplyVotes must not modify its input")
	}
}
