package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestSearchProfileChangesLeaveSavedSearchSnapshotIntact(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	path := "/v1/search-profiles"
	body := map[string]any{"name": "Local security", "query": map[string]any{
		"search-keywords": "security analyst, security engineer", "search-location": "Charleston, SC",
		"search-radius": "40", "search-pay-min": "70k", "search-require-pay": true,
	}}
	rec := apiJSON(t, s, http.MethodPost, path, body)
	var profile store.SearchProfile
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &profile) != nil || profile.Version != 1 {
		t.Fatalf("profile create: %d %s", rec.Code, rec.Body)
	}
	ctx := context.Background()
	saved, err := s.store.CreateSavedSearch(ctx, profile.Name, profile.QueryJSON, nil)
	if err != nil {
		t.Fatal(err)
	}

	body["name"] = "LOCAL SECURITY"
	if rec := apiJSON(t, s, http.MethodPost, path, body); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate profile accepted: %d %s", rec.Code, rec.Body)
	}
	body["name"] = "Remote security"
	body["query"] = map[string]any{"search-keywords": "security analyst", "search-work-mode": "Remote"}
	body["version"] = profile.Version
	itemPath := path + "/" + strconv.FormatInt(profile.ID, 10)
	rec = apiJSON(t, s, http.MethodPut, itemPath, body)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &profile) != nil || profile.Version != 2 {
		t.Fatalf("profile update: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, itemPath, body); rec.Code != http.StatusConflict {
		t.Fatalf("stale editor overwrote profile: %d %s", rec.Code, rec.Body)
	}
	unchanged, err := s.store.GetSavedSearch(ctx, saved.ID)
	if err != nil || unchanged.QueryJSON != saved.QueryJSON || unchanged.QueryJSON == profile.QueryJSON {
		t.Fatalf("profile changed saved query: %+v %v", unchanged, err)
	}
	if rec := apiJSON(t, s, http.MethodDelete, itemPath, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("profile delete: %d %s", rec.Code, rec.Body)
	}
}
