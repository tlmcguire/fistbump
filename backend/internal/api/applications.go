package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// applicationStages are the pipeline stages an application can be in.
var applicationStages = map[string]bool{"Saved": true, "Applied": true, "Interviewing": true, "Offered": true, "Rejected": true}

// appReadOnly lists the Application fields a PUT may send back but cannot change.
var appReadOnly = map[string]bool{"id": true, "job_id": true, "profile_id": true, "company_name": true,
	"position_title": true, "archived_at": true, "created_at": true, "updated_at": true}

const maxBulkIDs = 1000

// checkStage rejects a status that is not a pipeline stage.
func checkStage(status string) error {
	if !applicationStages[status] {
		return validationError("status", "status must be Saved, Applied, Interviewing, Offered or Rejected")
	}
	return nil
}

// checkBulkIDs rejects an empty or oversized id list.
func checkBulkIDs(ids []int64) error {
	if len(ids) == 0 || len(ids) > maxBulkIDs {
		return validationError("ids", "ids must have 1 to 1000 entries")
	}
	return nil
}

// checkFields validates and normalizes the writable fields of a in place.
func checkFields(a *models.Application) error {
	if err := checkStage(a.Status); err != nil {
		return err
	}
	var err error
	if a.DateApplied, err = date("date_applied", a.DateApplied); err != nil {
		return err
	}
	if a.NextStepDate, err = date("next_step_date", a.NextStepDate); err != nil {
		return err
	}
	if a.Notes, err = longText("notes", a.Notes); err != nil {
		return err
	}
	if a.Deadline, err = date("deadline", a.Deadline); err != nil {
		return err
	}
	a.PortalURL, err = portalURL(a.PortalURL)
	return err
}

// portalURL trims a portal link and accepts only http and https addresses with a host, since the
// app opens it in the browser. Blank clears it.
func portalURL(v *string) (*string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	t := strings.TrimSpace(*v)
	u, err := url.Parse(t)
	if err != nil || len(t) > 2000 || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, validationError("portal_url", "portal_url must be a web address starting with http:// or https://")
	}
	return &t, nil
}

// checkRejection validates the item-95 fields of a after a patch was merged onto it. The reason must be in
// the taxonomy and the note is trimmed and capped; both are kept only while the application is Rejected.
// Leaving Rejected clears them (the store logs it). Sending a value for an application that is not
// Rejected is a 422, except in the same request that moves it away from Rejected, where a client that
// writes the whole row back still works and the values are simply dropped.
func checkRejection(a *models.Application, patch map[string]json.RawMessage, prevStatus string) error {
	if a.Status != "Rejected" {
		for _, name := range []string{"rejection_reason", "rejection_note"} {
			raw, sent := patch[name]
			if sent && string(raw) != "null" && prevStatus != "Rejected" {
				return validationError(name, name+" can only be set while status is Rejected")
			}
		}
		a.RejectionReason, a.RejectionNote = nil, nil
		return nil
	}
	if a.RejectionReason != nil {
		if !store.ValidRejectionReason(*a.RejectionReason) {
			return validationError("rejection_reason", "rejection_reason must be one of "+strings.Join(store.RejectionReasons, ", "))
		}
	}
	if a.RejectionNote != nil {
		note := strings.TrimSpace(*a.RejectionNote)
		if len(note) > store.MaxRejectionNote {
			return validationError("rejection_note", "rejection_note is too long (1000 bytes at most)")
		}
		if note == "" {
			a.RejectionNote = nil
		} else {
			a.RejectionNote = &note
		}
	}
	return nil
}

// setAppliedDate fills today's local date when an application is Applied and has no date yet.
func setAppliedDate(a *models.Application) {
	if a.Status == "Applied" && a.DateApplied == nil {
		d := time.Now().Format("2006-01-02")
		a.DateApplied = &d
	}
}

// checkApplicationLinks checks that the job and the tailored resume exist, and that the tailored resume
// was written for the same job. Unknown ids are 422, as api.md says.
func checkApplicationLinks(ctx context.Context, data *store.Store, a models.Application) error {
	if _, err := data.GetJob(ctx, a.JobID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return validationError("job_id", "unknown job_id")
		}
		return err
	}
	if a.TailoredResumeID == nil {
		return nil
	}
	t, err := data.GetTailored(ctx, *a.TailoredResumeID)
	if errors.Is(err, store.ErrNotFound) {
		return validationError("tailored_resume_id", "unknown tailored_resume_id")
	}
	if err != nil {
		return err
	}
	if t.JobID != a.JobID {
		return validationError("tailored_resume_id", "tailored_resume_id is for a different job")
	}
	return nil
}

// writeApplicationByID reads an application back and writes it as the response.
func (s *Server) writeApplicationByID(w http.ResponseWriter, ctx context.Context, id int64) error {
	out, err := s.store.GetApplication(ctx, id)
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// appList handles GET /v1/applications.
func (s *Server) appList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := store.ApplicationFilter{Status: q.Get("status"), Q: q.Get("q"), Archived: q.Get("archived")}
	if f.Status != "" {
		if err := checkStage(f.Status); err != nil {
			return err
		}
	}
	if len(f.Q) > maxShortText {
		return validationError("q", "q is too long")
	}
	if f.Archived != "" && f.Archived != "include" && f.Archived != "only" {
		return validationError("archived", "archived must be include or only")
	}
	list, err := s.store.ListApplications(r.Context(), f)
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// appCreate handles POST /v1/applications. One application per job: a second one is 409 and
// names the existing application.
func (s *Server) appCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		JobID            int64   `json:"job_id"`
		BaseResumeID     *int64  `json:"base_resume_id"`
		TailoredResumeID *int64  `json:"tailored_resume_id"`
		Status           *string `json:"status"`
		DateApplied      *string `json:"date_applied"`
		NextStepDate     *string `json:"next_step_date"`
		Notes            *string `json:"notes"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	a := models.Application{
		JobID: body.JobID, BaseResumeID: body.BaseResumeID, TailoredResumeID: body.TailoredResumeID,
		Status: "Saved", DateApplied: body.DateApplied, NextStepDate: body.NextStepDate, Notes: body.Notes,
	}
	if body.Status != nil {
		a.Status = *body.Status
	}
	if err := checkFields(&a); err != nil {
		return err
	}
	setAppliedDate(&a)
	if err := checkApplicationLinks(r.Context(), s.store, a); err != nil {
		return err
	}

	out, err := s.store.CreateApplication(r.Context(), a)
	if errors.Is(err, store.ErrConflict) {
		// The job may already be tracked. If it is not, the conflict has another cause (such as
		// no profile) and falls through to the generic conflict below.
		if id, idErr := s.store.JobApplicationID(r.Context(), a.JobID); idErr == nil {
			e := conflict("job already has an application")
			e.Details = map[string]any{"application_id": id}
			return e
		}
	}
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// appGet handles GET /v1/applications/{id}.
func (s *Server) appGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return s.writeApplicationByID(w, r.Context(), id)
}

// appEvents handles GET /v1/applications/{id}/events: the application's activity log, oldest
// first. The log is append-only and records what changed, when, and which bulk batch moved it.
func (s *Server) appEvents(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	events, err := s.store.ListApplicationEvents(r.Context(), id)
	if err != nil {
		return storeError(err, "Application events")
	}
	writeJSON(w, http.StatusOK, events)
	return nil
}

// appUpdate handles PUT /v1/applications/{id}: any subset of the writable fields. A null clears
// an optional field. Setting Applied with no date fills today's.
func (s *Server) appUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var patch map[string]json.RawMessage
	if err := decodeJSON(w, r, &patch); err != nil {
		return err
	}
	if _, exists := patch["exported_pdf_path"]; exists && r.Context().Value(agentIdentityKey{}) != nil {
		return validationError("exported_pdf_path", "The desktop app records paths for files it exports")
	}
	var out models.Application
	prevStatus := ""
	err = s.store.WithTx(r.Context(), func(tx *store.Store) error {
		a, err := tx.GetApplication(r.Context(), id)
		if err != nil {
			return err
		}
		prevStatus = a.Status
		fields := map[string]any{
			"status": &a.Status, "date_applied": &a.DateApplied, "next_step_date": &a.NextStepDate,
			"notes": &a.Notes, "base_resume_id": &a.BaseResumeID, "tailored_resume_id": &a.TailoredResumeID,
			"portal_url": &a.PortalURL, "deadline": &a.Deadline,
			"exported_pdf_path": &a.ExportedPDFPath, "rejection_reason": &a.RejectionReason, "rejection_note": &a.RejectionNote,
		}
		for name, raw := range patch {
			if appReadOnly[name] {
				continue
			}
			dst, ok := fields[name]
			if !ok {
				return validationError(name, "unknown field "+name)
			}
			if err := json.Unmarshal(raw, dst); err != nil {
				return validationError(name, name+" has the wrong type")
			}
		}
		if err := checkFields(&a); err != nil {
			return err
		}
		if err := checkRejection(&a, patch, prevStatus); err != nil {
			return err
		}
		setAppliedDate(&a)
		if err := checkApplicationLinks(r.Context(), tx, a); err != nil {
			return err
		}
		out, err = tx.UpdateApplication(r.Context(), id, a)
		return err
	})
	if err != nil {
		return storeError(err, "Application")
	}
	// Item 39: a stage change is a whitelisted webhook event. The payload is the
	// application id and its stages only — no notes, no job text.
	if prevStatus != out.Status {
		s.events.Publish("application-status", map[string]any{"id": out.ID, "job_id": out.JobID, "status": out.Status})
		// Round 5: moving to Interviewing builds the deterministic prep pack (a failure here
		// never fails the request; the next read of the pack rebuilds it).
		if out.Status == "Interviewing" && prevStatus != "Interviewing" {
			s.ensurePrepPack(r.Context(), out)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// appDelete handles DELETE /v1/applications/{id}.
func (s *Server) appDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// appBulkStatus handles POST /v1/applications/bulk-status: all or nothing.
func (s *Server) appBulkStatus(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs    []int64 `json:"ids"`
		Status string  `json:"status"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := checkBulkIDs(body.IDs); err != nil {
		return err
	}
	if err := checkStage(body.Status); err != nil {
		return err
	}
	out, err := s.store.BulkStatus(r.Context(), body.IDs, body.Status)
	if err != nil {
		return storeError(err, "Application")
	}
	// Round 5: bulk moves to Interviewing build the prep packs the same way a single move does.
	if body.Status == "Interviewing" {
		for _, a := range out {
			s.ensurePrepPack(r.Context(), a)
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// appArchive handles POST /v1/applications/{id}/archive. The status does not change.
func (s *Server) appArchive(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.ArchiveApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	return s.writeApplicationByID(w, r.Context(), id)
}

// appUnarchive handles POST /v1/applications/{id}/unarchive.
func (s *Server) appUnarchive(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.UnarchiveApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	return s.writeApplicationByID(w, r.Context(), id)
}

// appBulkArchive handles POST /v1/applications/bulk-archive: archived true hides, false restores.
func (s *Server) appBulkArchive(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		IDs      []int64 `json:"ids"`
		Archived bool    `json:"archived"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := checkBulkIDs(body.IDs); err != nil {
		return err
	}
	out, err := s.store.BulkArchive(r.Context(), body.IDs, body.Archived)
	if err != nil {
		return storeError(err, "Application")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
