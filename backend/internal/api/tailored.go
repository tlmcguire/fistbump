package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/diff"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/render"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// tailoredCreated is the create response: the tailored resume plus any changes that could not be placed.
type tailoredCreated struct {
	models.TailoredResume
	Warnings []string `json:"warnings"`
}

// tailoredCreate handles POST /v1/tailored-resumes. With a revision_id it applies the user's decisions to
// the base resume, so every suggestion must be decided first. With a job_id and no revision_id it starts
// from the base resume as it is, for a person who wants to edit it by hand without any suggestions.
func (s *Server) tailoredCreate(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		RevisionID   int64  `json:"revision_id"`
		JobID        int64  `json:"job_id"`
		BaseResumeID *int64 `json:"base_resume_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if req.RevisionID < 1 {
		return s.tailoredBlank(w, r, req.JobID, req.BaseResumeID)
	}

	ctx := r.Context()
	rev, err := s.store.GetRevision(ctx, req.RevisionID)
	if err != nil {
		return storeError(err, "Revision")
	}
	if rev.Status != "done" {
		return conflict("The revision is not finished")
	}
	suggestions, err := s.store.ListSuggestions(ctx, rev.ID)
	if err != nil {
		return err
	}
	pending := 0
	for _, sg := range suggestions {
		if sg.State == "pending" {
			pending++
		}
	}
	if pending > 0 {
		e := conflict(fmt.Sprintf("%d suggestions still need a decision", pending))
		e.Details = map[string]any{"pending": pending}
		return e
	}

	base, err := s.baseContent(ctx, rev.BaseResumeID)
	if err != nil {
		return err
	}
	// A suggestion whose final text is its original changes nothing, so it is not applied.
	var changes []render.Change
	for _, sg := range suggestions {
		if final := sg.Final(); final != sg.OriginalText {
			changes = append(changes, render.Change{Original: sg.OriginalText, Final: final})
		}
	}
	content, notFound := render.Apply(base, changes)
	warnings := []string{}
	for _, c := range notFound {
		warnings = append(warnings, warning(c))
	}

	created, err := s.store.CreateTailored(ctx, models.TailoredResume{
		JobID:        rev.JobID,
		RevisionID:   &rev.ID,
		BaseResumeID: rev.BaseResumeID,
		Content:      content,
		BaseContent:  base,
	})
	if err != nil {
		return storeError(err, "Tailored resume")
	}
	writeJSON(w, http.StatusCreated, tailoredCreated{TailoredResume: created, Warnings: warnings})
	return nil
}

// tailoredBlank saves a copy of the base resume for a job, with no suggestions behind it.
func (s *Server) tailoredBlank(w http.ResponseWriter, r *http.Request, jobID int64, baseID *int64) error {
	if jobID < 1 {
		return validationError("revision_id", "revision_id or job_id is required")
	}
	ctx := r.Context()
	if _, err := s.store.GetJob(ctx, jobID); err != nil {
		return storeError(err, "Job")
	}
	if baseID != nil {
		if _, err := s.store.GetResume(ctx, *baseID); errors.Is(err, store.ErrNotFound) {
			return validationError("base_resume_id", "base_resume_id does not match a saved resume")
		} else if err != nil {
			return err
		}
	}
	base, err := s.baseContent(ctx, baseID)
	if err != nil {
		return err
	}
	created, err := s.store.CreateTailored(ctx, models.TailoredResume{JobID: jobID, BaseResumeID: baseID, Content: base, BaseContent: base})
	if err != nil {
		return storeError(err, "Tailored resume")
	}
	writeJSON(w, http.StatusCreated, tailoredCreated{TailoredResume: created, Warnings: []string{}})
	return nil
}

// baseContent is the text the revision started from: the saved resume it named, or the master
// resume as it is now.
func (s *Server) baseContent(ctx context.Context, baseResumeID *int64) (string, error) {
	if baseResumeID != nil {
		saved, err := s.store.GetResume(ctx, *baseResumeID)
		if err == nil {
			return saved.Content, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return "", err
		}
	}
	master, err := s.store.GetMaster(ctx)
	if err != nil {
		return "", err
	}
	return render.Master(master), nil
}

// warning describes a change that could not be placed in the base resume.
func warning(c render.Change) string {
	if c.Original == "" {
		return "The summary was not added because the base resume already has one"
	}
	text := []rune(c.Original)
	if len(text) > 60 {
		text = append(text[:60], '…')
	}
	return fmt.Sprintf("A change was not applied because %q is not in the base resume", string(text))
}

// tailoredList handles GET /v1/tailored-resumes?job_id=, newest first and without the text.
func (s *Server) tailoredList(w http.ResponseWriter, r *http.Request) error {
	jobID, err := jobIDQuery(r)
	if err != nil {
		return err
	}
	list, err := s.store.ListTailored(r.Context(), jobID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) tailoredGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	t, err := s.store.GetTailored(r.Context(), id)
	if err != nil {
		return storeError(err, "Tailored resume")
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

// tailoredDiff handles GET /v1/tailored-resumes/{id}/diff, comparing the base with the result.
func (s *Server) tailoredDiff(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	t, err := s.store.GetTailored(r.Context(), id)
	if err != nil {
		return storeError(err, "Tailored resume")
	}
	master, err := s.store.GetMaster(r.Context())
	if err != nil {
		return err
	}

	// Name the experience behind each experience heading, using the heading render.Master writes.
	experiences := map[string]int64{}
	for _, e := range master.Experiences {
		experiences["### "+render.Escape(e.JobTitle+", "+e.CompanyName)] = e.ID
	}
	hunks := diff.Hunks(t.BaseContent, t.Content)
	for i := range hunks {
		if expID, ok := experiences[hunks[i].Heading]; ok {
			hunks[i].TargetID = &expID
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"hunks": hunks})
	return nil
}

// tailoredUpdate handles PUT /v1/tailored-resumes/{id}: the user's own edit of the resume text.
func (s *Server) tailoredUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Content string `json:"content"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Content) == "" {
		return validationError("content", "content cannot be empty")
	}
	if len(body.Content) > 1<<20 {
		return validationError("content", "content is too long")
	}
	t, err := s.store.UpdateTailoredContent(r.Context(), id, body.Content)
	if err != nil {
		return storeError(err, "Tailored resume")
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (s *Server) tailoredDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteTailored(r.Context(), id); err != nil {
		return storeError(err, "Tailored resume")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// tailoredLibrary handles GET /v1/tailored-library?q=: every tailored resume with its job and stage, searchable.
func (s *Server) tailoredLibrary(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query().Get("q")
	if len([]rune(q)) > 100 {
		return validationFailed("The search is too long")
	}
	track, err := trackFilter(r)
	if err != nil {
		return err
	}
	list, err := s.store.LibraryTailored(r.Context(), q, track)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}
