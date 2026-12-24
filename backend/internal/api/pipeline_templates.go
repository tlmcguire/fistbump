package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 108: canned stage sequences per job type. Applying a template to a job creates
// a new application at the template's first stage and records the template on it.
// Without a template, applications keep the fixed default sequence.

type templateBody struct {
	Name    string   `json:"name"`
	JobType string   `json:"job_type"`
	Stages  []string `json:"stages"`
}

func readTemplate(b templateBody) (store.TemplateInput, error) {
	name := strings.TrimSpace(b.Name)
	if name == "" {
		return store.TemplateInput{}, validationError("name", "Give the template a name")
	}
	if len(name) > 120 {
		return store.TemplateInput{}, validationError("name", "That name is too long")
	}
	if len(b.Stages) == 0 || len(b.Stages) > len(applicationStages) {
		return store.TemplateInput{}, validationError("stages", "A template needs at least one stage")
	}
	seen := map[string]bool{}
	for _, st := range b.Stages {
		if !applicationStages[st] {
			return store.TemplateInput{}, validationError("stages", "stages must be Saved, Applied, Interviewing, Offered or Rejected")
		}
		if seen[st] {
			return store.TemplateInput{}, validationError("stages", "Each stage may appear only once")
		}
		seen[st] = true
	}
	return store.TemplateInput{Name: name, JobType: strings.TrimSpace(b.JobType), Stages: b.Stages}, nil
}

// GET /v1/pipeline-templates
func (s *Server) templateList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListPipelineTemplates(r.Context())
	if err != nil {
		return storeError(err, "Pipeline templates")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// POST /v1/pipeline-templates
func (s *Server) templateCreate(w http.ResponseWriter, r *http.Request) error {
	var b templateBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readTemplate(b)
	if err != nil {
		return err
	}
	out, err := s.store.CreatePipelineTemplate(r.Context(), in)
	if err != nil {
		return storeError(err, "Pipeline template")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// PUT /v1/pipeline-templates/{id}
func (s *Server) templateUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b templateBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readTemplate(b)
	if err != nil {
		return err
	}
	out, err := s.store.UpdatePipelineTemplate(r.Context(), id, in)
	if err != nil {
		return storeError(err, "Pipeline template")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// DELETE /v1/pipeline-templates/{id}
func (s *Server) templateDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeletePipelineTemplate(r.Context(), id); err != nil {
		return storeError(err, "Pipeline template")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// POST /v1/pipeline-templates/{id}/apply {job_id}: create an application for the job
// at the template's first stage, recording the template.
func (s *Server) templateApply(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		JobID int64 `json:"job_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	tmpl, err := s.store.GetPipelineTemplate(r.Context(), id)
	if err != nil {
		return storeError(err, "Pipeline template")
	}
	if body.JobID < 1 {
		return validationError("job_id", "Choose a job to start tracking")
	}
	if err := checkApplicationLinks(r.Context(), s.store, models.Application{JobID: body.JobID}); err != nil {
		return err
	}
	out, err := s.store.CreateApplication(r.Context(), models.Application{
		JobID: body.JobID, Status: tmpl.Stages[0], PipelineTemplateID: &tmpl.ID,
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			return conflict("That job is already tracked")
		}
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}
