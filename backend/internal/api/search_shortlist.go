package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func validateShortlistRule(rule store.SearchShortlistRule) error {
	if rule.MinimumPay < 0 || rule.MinimumPay > maxPay || rule.MinimumFit < 0 || rule.MinimumFit > 100 ||
		rule.MinimumSemanticFit < 0 || rule.MinimumSemanticFit > 100 {
		return validationError("rule", "Use a valid yearly minimum pay and scores from 0 to 100.")
	}
	q := connectors.Query{WorkMode: rule.WorkMode, Clearance: rule.Clearance, Limit: 20}
	if q.WorkMode == "" {
		q.WorkMode = connectors.WorkModeAny
	}
	if err := q.Validate(); err != nil {
		return validationError("rule", err.Error())
	}
	return nil
}

func (s *Server) savedShortlistGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	rule, err := s.store.SearchShortlistRule(r.Context(), id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return storeError(err, "Shortlist rule")
	}
	entries, err := s.store.SearchShortlist(r.Context(), id)
	if err != nil {
		return storeError(err, "Search shortlist")
	}
	writeJSON(w, http.StatusOK, struct {
		Rule    *store.SearchShortlistRule   `json:"rule"`
		Entries []store.SearchShortlistEntry `json:"entries"`
	}{rule, entries})
	return nil
}

func (s *Server) savedShortlistRulePut(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Rule json.RawMessage `json:"rule"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	var rule *store.SearchShortlistRule
	decoder := json.NewDecoder(bytes.NewReader(body.Rule))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rule); err != nil {
		return validationError("rule", "Provide a shortlist rule or explicitly turn it off.")
	}
	if rule != nil {
		if err := validateShortlistRule(*rule); err != nil {
			return err
		}
		if rule.WorkMode == connectors.WorkModeAny {
			rule.WorkMode = ""
		}
		if rule.MinimumSemanticFit > 0 {
			// A semantic threshold needs the scores it filters on. Without an embedding
			// model no search records them, and the rule would silently exclude everything.
			if _, ok := s.embeddingModelID(); !ok {
				return validationError("minimum_semantic_fit", "Install an embedding model in Settings before setting a semantic minimum.")
			}
		}
		// The server owns the version: every save bumps it, so a changed rule is visible
		// instead of silently altering what enabled schedules do. The first save is version 1.
		previous, err := s.store.SearchShortlistRule(r.Context(), id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return storeError(err, "Shortlist rule")
		}
		version := 1
		if previous != nil && previous.Version >= 1 {
			version = previous.Version + 1
		}
		rule.Version = version
	}
	if err := s.store.SetSearchShortlistRule(r.Context(), id, rule); err != nil {
		return storeError(err, "Shortlist rule")
	}
	writeJSON(w, http.StatusOK, struct {
		Rule *store.SearchShortlistRule `json:"rule"`
	}{rule})
	return nil
}

func (s *Server) savedShortlistPreview(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var rule store.SearchShortlistRule
	if err := decodeJSON(w, r, &rule); err != nil {
		return err
	}
	if err := validateShortlistRule(rule); err != nil {
		return err
	}
	if rule.WorkMode == connectors.WorkModeAny {
		rule.WorkMode = ""
	}
	preview, err := s.store.PreviewSearchShortlist(r.Context(), id, rule)
	if err != nil {
		return storeError(err, "Shortlist preview")
	}
	writeJSON(w, http.StatusOK, preview)
	return nil
}

func (s *Server) savedShortlistDismiss(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Identity  string `json:"identity"`
		Dismissed *bool  `json:"dismissed"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Identity == "" || len(body.Identity) > 8192 || body.Dismissed == nil {
		return validationError("identity", "Choose a shortlist entry and whether to dismiss it.")
	}
	if err := s.store.SetShortlistDismissed(r.Context(), id, body.Identity, *body.Dismissed); err != nil {
		return storeError(err, "Shortlist entry")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
