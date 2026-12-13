package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Profiles fill the Find form. Saved searches keep their own copy of those fields.
func (s *Server) searchProfilesList(w http.ResponseWriter, r *http.Request) error {
	profiles, err := s.store.SearchProfiles(r.Context())
	if err != nil {
		return storeError(err, "Search profiles")
	}
	writeJSON(w, http.StatusOK, profiles)
	return nil
}

func readSearchProfile(w http.ResponseWriter, r *http.Request) (store.SearchProfile, error) {
	var body struct {
		Name    string          `json:"name"`
		Query   json.RawMessage `json:"query"`
		Version int64           `json:"version"`
	}
	if err := decodeJSONLimit(w, r, &body, 16<<10); err != nil {
		return store.SearchProfile{}, err
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len(body.Name) > 120 {
		return store.SearchProfile{}, validationError("name", "Enter a profile name of up to 120 bytes.")
	}
	if raw := bytes.TrimSpace(body.Query); len(raw) < 2 || raw[0] != '{' {
		return store.SearchProfile{}, validationError("query", "Choose filters for this search profile.")
	}
	var fields pinnedSearchFields
	decoder := json.NewDecoder(bytes.NewReader(body.Query))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		return store.SearchProfile{}, validationError("query", "The profile contains an unsupported search filter.")
	}
	q, err := savedConnectorQuery(string(body.Query), 20, 0)
	if err != nil {
		return store.SearchProfile{}, err
	}
	if q.WorkMode == "" {
		q.WorkMode = connectors.WorkModeAny
	}
	if err := q.Validate(); err != nil {
		return store.SearchProfile{}, validationError("query", err.Error())
	}
	return store.SearchProfile{Name: body.Name, QueryJSON: string(body.Query), Version: body.Version}, nil
}

func (s *Server) searchProfileCreate(w http.ResponseWriter, r *http.Request) error {
	input, err := readSearchProfile(w, r)
	if err != nil {
		return err
	}
	profile, err := s.store.CreateSearchProfile(r.Context(), input)
	if errors.Is(err, store.ErrConflict) {
		return conflict("A search profile with this name already exists.")
	}
	if err != nil {
		return storeError(err, "Search profile")
	}
	writeJSON(w, http.StatusCreated, profile)
	return nil
}

func (s *Server) searchProfileUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	input, err := readSearchProfile(w, r)
	if err != nil {
		return err
	}
	if input.Version < 1 {
		return validationError("version", "Reload the search profile before editing.")
	}
	input.ID = id
	profile, err := s.store.UpdateSearchProfile(r.Context(), input)
	if errors.Is(err, store.ErrConflict) {
		return conflict("This profile changed or its name is already in use. Reload profiles and try again.")
	}
	if err != nil {
		return storeError(err, "Search profile")
	}
	writeJSON(w, http.StatusOK, profile)
	return nil
}

func (s *Server) searchProfileDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteSearchProfile(r.Context(), id); err != nil {
		return storeError(err, "Search profile")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
