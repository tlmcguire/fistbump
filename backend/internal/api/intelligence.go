package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// The personal-intelligence routes. What is learned about the person is sealed in the database (see the
// secure package); these handlers only ever return it to the app itself, on the local socket.

func intelError(err error, what string) error {
	if errors.Is(err, store.ErrLocked) {
		return &apiError{Status: http.StatusConflict, Code: "intelligence_locked",
			Message: "The intel data was saved with a different key. Reset it to start again."}
	}
	return storeError(err, what)
}

func (s *Server) intelLearning(r *http.Request) bool {
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return true
	}
	return values["intelligence.learning"] != "off"
}

type intelOverviewResponse struct {
	store.Overview
	KeySource string `json:"key_source"`
}

func (s *Server) intelligenceGet(w http.ResponseWriter, r *http.Request) error {
	ov, err := s.intel.Overview(r.Context(), s.intelLearning(r))
	if err != nil {
		return intelError(err, "Intelligence")
	}
	writeJSON(w, http.StatusOK, intelOverviewResponse{Overview: ov, KeySource: s.dataKeySource})
	return nil
}

func (s *Server) intelligenceBrief(w http.ResponseWriter, r *http.Request) error {
	brief, err := s.intel.Brief(r.Context())
	if err != nil {
		return intelError(err, "Intelligence")
	}
	writeJSON(w, http.StatusOK, map[string]string{"brief": brief})
	return nil
}

func (s *Server) intelligenceLearningPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	value := "off"
	if b.Enabled {
		value = "on"
	}
	raw, _ := json.Marshal(value)
	if err := s.store.PutSettings(r.Context(), map[string]json.RawMessage{"intelligence.learning": raw}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": b.Enabled})
	return nil
}

func (s *Server) intelligenceForget(w http.ResponseWriter, r *http.Request) error {
	if err := s.intel.Forget(r.Context()); err != nil {
		return intelError(err, "Intelligence")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const maxIntelText = 200

func cleanIntelText(field, v string, required bool) (string, error) {
	v = strings.TrimSpace(v)
	if required && v == "" {
		return "", validationError(field, "Enter a "+field)
	}
	if len(v) > maxIntelText*2 {
		return "", validationError(field, "The "+field+" is too long")
	}
	return v, nil
}

func (s *Server) intelligenceSkillPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	name, err := cleanIntelText("name", b.Name, true)
	if err != nil {
		return err
	}
	if len(name) > 80 {
		return validationError("name", "The name is too long")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if b.Status == "" {
		b.Status = "learning"
	}
	if !store.SkillStatuses[b.Status] {
		return validationError("status", "status must be learning, want or practiced")
	}
	sk, err := s.intel.PutSkill(r.Context(), name, b.Status, note)
	if err != nil {
		return intelError(err, "Skill")
	}
	writeJSON(w, http.StatusOK, sk)
	return nil
}

func (s *Server) intelligenceSkillDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeleteSkill(r.Context(), id); err != nil {
		return intelError(err, "Skill")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) intelligencePreferencePut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Kind     string `json:"kind"`
		Value    string `json:"value"`
		Polarity int    `json:"polarity"`
		Note     string `json:"note"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if !store.PreferenceKinds[b.Kind] {
		return validationError("kind", "kind must be skill, company, mode, place or word")
	}
	value, err := cleanIntelText("value", b.Value, true)
	if err != nil {
		return err
	}
	if len(value) > 80 {
		return validationError("value", "The value is too long")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if b.Polarity != 1 && b.Polarity != -1 {
		return validationError("polarity", "polarity must be 1 (like) or -1 (dislike)")
	}
	p, err := s.intel.PutPreference(r.Context(), b.Kind, value, b.Polarity, note)
	if err != nil {
		return intelError(err, "Preference")
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (s *Server) intelligencePreferenceDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeletePreference(r.Context(), id); err != nil {
		return intelError(err, "Preference")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) intelligenceFeedback(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		JobID    int64  `json:"job_id"`
		Polarity int    `json:"polarity"`
		Note     string `json:"note"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if b.JobID < 1 {
		return validationError("job_id", "Choose a job")
	}
	if b.Polarity != 1 && b.Polarity != -1 {
		return validationError("polarity", "polarity must be 1 (like) or -1 (dislike)")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if err := s.intel.Feedback(r.Context(), b.JobID, b.Polarity, note); err != nil {
		return intelError(err, "Job")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
