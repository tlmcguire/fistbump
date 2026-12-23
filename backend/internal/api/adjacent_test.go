package api

import (
	"net/http"
	"testing"
)

func TestAdjacentSuggestionsEmpty(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodGet, "/v1/suggestions/adjacent", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/suggestions/adjacent/mute", map[string]any{"soc": "15-2051", "kind": "mute"})
	if rec.Code != http.StatusOK {
		t.Fatalf("mute status %d", rec.Code)
	}
}
