package api

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (s *Server) savedSearchList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListSavedSearches(r.Context())
	if err != nil {
		return storeError(err, "Saved search")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) savedSearchCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name      string          `json:"name"`
		Query     json.RawMessage `json:"query"`
		QueryJSON string          `json:"query_json"`
		SeenKeys  []string        `json:"seen_keys"`
	}
	if err := decodeJSONLimit(w, r, &body, maxFetchBody); err != nil {
		return err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 120 {
		return validationError("name", "Enter a name for this saved search (1–120 characters)")
	}
	qJSON := strings.TrimSpace(body.QueryJSON)
	if qJSON == "" && len(body.Query) > 0 {
		qJSON = string(body.Query)
	}
	if qJSON == "" || !json.Valid([]byte(qJSON)) {
		return validationError("query", "Saved search query must be valid JSON")
	}
	created, err := s.store.CreateSavedSearch(r.Context(), name, qJSON, body.SeenKeys)
	if err != nil {
		return storeError(err, "Saved search")
	}
	writeJSON(w, http.StatusCreated, created)
	return nil
}

// savedSearchUpdate changes the name and criteria of a saved search, so the person can retarget an
// automation without pinning a new one and losing its history.
func (s *Server) savedSearchUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Name  string          `json:"name"`
		Query json.RawMessage `json:"query"`
	}
	if err := decodeJSONLimit(w, r, &body, maxFetchBody); err != nil {
		return err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 120 {
		return validationError("name", "Enter a name for this saved search (1–120 characters)")
	}
	var object map[string]any
	if err := json.Unmarshal(body.Query, &object); err != nil || object == nil {
		return validationError("query", "Saved search query must be a JSON object")
	}
	updated, err := s.store.UpdateSavedSearch(r.Context(), id, name, string(body.Query))
	if err != nil {
		return storeError(err, "Saved search")
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}

func (s *Server) savedSearchMarkSeen(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		SeenKeys []string `json:"seen_keys"`
	}
	if err := decodeJSONLimit(w, r, &body, maxFetchBody); err != nil {
		return err
	}
	updated, err := s.store.UpdateSavedSearchRun(r.Context(), id, body.SeenKeys)
	if err != nil {
		return storeError(err, "Saved search")
	}
	writeJSON(w, http.StatusOK, updated)
	return nil
}

// AutoSaveRule is a saved search's intake rule (item 17): new postings the check
// finds are saved as jobs when their fit is at least MinFit percent and they list
// no more than MaxMissing real gaps. The API layer validates and normalizes it;
// the scheduler reads it back from saved_searches.rules_json.
type AutoSaveRule struct {
	AutoSave   bool `json:"auto_save"`
	MinFit     int  `json:"min_fit"`
	MaxMissing int  `json:"max_missing"`
}

func (s *Server) savedSearchRulesPut(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var rule AutoSaveRule
	if err := decodeJSON(w, r, &rule); err != nil {
		return err
	}
	if rule.MinFit < 0 || rule.MinFit > 100 {
		return validationError("min_fit", "Minimum fit is a percentage between 0 and 100.")
	}
	if rule.MaxMissing < 0 || rule.MaxMissing > 50 {
		return validationError("max_missing", "Maximum missing skills is between 0 and 50.")
	}
	normalized, err := json.Marshal(rule)
	if err != nil {
		return err
	}
	out, err := s.store.SetSavedSearchRules(r.Context(), id, string(normalized))
	if err != nil {
		return storeError(err, "Saved search")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) savedSearchDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteSavedSearch(r.Context(), id); err != nil {
		return storeError(err, "Saved search")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
