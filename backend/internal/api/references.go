package api

import (
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 111: references per application, with the resume versions shared and contact notes.

type referenceBody struct {
	Name           string   `json:"name"`
	Contact        string   `json:"contact"`
	ResumeVersions []string `json:"resume_versions"`
	Notes          string   `json:"notes"`
}

func readReference(b referenceBody) (store.ReferenceInput, error) {
	if strings.TrimSpace(b.Name) == "" {
		return store.ReferenceInput{}, validationError("name", "Give the reference a name")
	}
	if len(b.Name) > 120 || len(b.Contact) > 200 || len(b.Notes) > 4000 {
		return store.ReferenceInput{}, validationError("name", "That field is too long")
	}
	if len(b.ResumeVersions) > 20 {
		return store.ReferenceInput{}, validationError("resume_versions", "At most 20 resume versions")
	}
	return store.ReferenceInput{Name: b.Name, Contact: b.Contact, ResumeVersions: b.ResumeVersions, Notes: b.Notes}, nil
}

// GET /v1/applications/{id}/references
func (s *Server) referenceList(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	list, err := s.store.ListReferences(r.Context(), id)
	if err != nil {
		return storeError(err, "References")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// POST /v1/applications/{id}/references
func (s *Server) referenceCreate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b referenceBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readReference(b)
	if err != nil {
		return err
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	out, err := s.store.CreateReference(r.Context(), id, in)
	if err != nil {
		return storeError(err, "Reference")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// PUT /v1/references/{id}
func (s *Server) referenceUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b referenceBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readReference(b)
	if err != nil {
		return err
	}
	out, err := s.store.UpdateReference(r.Context(), id, in)
	if err != nil {
		return storeError(err, "Reference")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// DELETE /v1/references/{id}
func (s *Server) referenceDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteReference(r.Context(), id); err != nil {
		return storeError(err, "Reference")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
