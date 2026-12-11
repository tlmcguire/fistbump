package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Only these desktop handlers accept a workflow credential. Keep connection management,
// storage reset, credential settings and external submission outside this router.
func (s *Server) registerAgentWorkflow(mux *http.ServeMux) {
	for _, route := range []route{
		{"POST /v1/agent/alerts/inbox", s.listJobAlertInbox},
		{"DELETE /v1/agent/alerts/inbox/{id}", s.dismissJobAlert},
		{"GET /v1/agent/saved-search-schedules", s.savedScheduleList},
		{"GET /v1/agent/saved-searches/{id}/schedule", s.savedScheduleGet},
		{"PUT /v1/agent/saved-searches/{id}/schedule", s.savedSchedulePut},
		{"GET /v1/agent/saved-searches", s.savedSearchList},
		{"POST /v1/agent/saved-searches", s.savedSearchCreate},
		{"POST /v1/agent/saved-searches/{id}/run", s.agentRunSavedSearch},
		{"POST /v1/agent/saved-searches/{id}/mark-seen", s.savedSearchMarkSeen},
		{"DELETE /v1/agent/saved-searches/{id}", s.savedSearchDelete},
		{"GET /v1/agent/jobs", s.jobList},
		{"POST /v1/agent/jobs", s.jobCreate},
		{"POST /v1/agent/jobs/parse", s.jobParse},
		{"POST /v1/agent/jobs/batch", s.jobBatch},
		{"POST /v1/agent/approvals/delete-records", s.agentProposeDeletion},
		{"GET /v1/agent/jobs/{id}", s.jobGet},
		{"PUT /v1/agent/jobs/{id}", s.jobUpdate},
		{"POST /v1/agent/jobs/{id}/archive", s.jobArchive},
		{"POST /v1/agent/jobs/{id}/unarchive", s.jobUnarchive},
		{"POST /v1/agent/jobs/{id}/trash", s.jobTrash},
		{"POST /v1/agent/jobs/{id}/restore", s.jobRestore},
		{"POST /v1/agent/jobs/{id}/analyze", s.jobAnalyze},
		{"GET /v1/agent/applications", s.appList},
		{"GET /v1/agent/applications/{id}", s.appGet},
		{"POST /v1/agent/applications", s.appCreate},
		{"PUT /v1/agent/applications/{id}", s.appUpdate},
		{"POST /v1/agent/applications/{id}/archive", s.appArchive},
		{"POST /v1/agent/applications/{id}/unarchive", s.appUnarchive},
		{"GET /v1/agent/applications/export", s.appExportCSV},
		{"GET /v1/agent/applications/stats", s.appStats},
		{"GET /v1/agent/applications/{id}/ics", s.appExportICS},
		{"POST /v1/agent/applications/bulk-status", s.appBulkStatus},
		{"POST /v1/agent/applications/bulk-archive", s.appBulkArchive},
		{"GET /v1/agent/events", s.eventList},
		{"POST /v1/agent/events", s.eventCreate},
		{"PUT /v1/agent/events/{id}", s.eventUpdate},
		{"DELETE /v1/agent/events/{id}", s.eventDelete},
		{"GET /v1/agent/resume", s.resumeGet},
		{"POST /v1/agent/resume/import", s.resumeImport},
		{"POST /v1/agent/resume/import/apply", s.resumeImportApply},
		{"PUT /v1/agent/resume/profile", s.profilePut},
		{"POST /v1/agent/resume/experiences", s.experienceCreate},
		{"PUT /v1/agent/resume/experiences/{id}", s.experienceUpdate},
		{"DELETE /v1/agent/resume/experiences/{id}", s.experienceDelete},
		{"POST /v1/agent/resume/education", s.educationCreate},
		{"PUT /v1/agent/resume/education/{id}", s.educationUpdate},
		{"DELETE /v1/agent/resume/education/{id}", s.educationDelete},
		{"GET /v1/agent/resume/preview", s.resumePreview},
		{"GET /v1/agent/resume/audit", s.resumeAudit},
		{"POST /v1/agent/resume/export", s.resumeExport},
		{"GET /v1/agent/resumes", s.resumeList},
		{"GET /v1/agent/resumes/{id}", s.resumeGetOne},
		{"POST /v1/agent/resumes", s.resumeCreate},
		{"PUT /v1/agent/resumes/{id}", s.resumeUpdate},
		{"DELETE /v1/agent/resumes/{id}", s.resumeDelete},
		{"POST /v1/agent/revisions", s.revisionCreate},
		{"GET /v1/agent/revisions", s.revisionList},
		{"GET /v1/agent/revisions/{id}", s.revisionGet},
		{"POST /v1/agent/revisions/{id}/cancel", s.revisionCancel},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/accept", s.suggestionAccept},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/reject", s.suggestionReject},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/edit", s.suggestionEdit},
		{"GET /v1/agent/tailored-library", s.tailoredLibrary},
		{"POST /v1/agent/tailored-resumes", s.tailoredCreate},
		{"GET /v1/agent/tailored-resumes/{id}", s.tailoredGet},
		{"GET /v1/agent/tailored-resumes/{id}/diff", s.tailoredDiff},
		{"PUT /v1/agent/tailored-resumes/{id}", s.tailoredUpdate},
		{"POST /v1/agent/tailored-resumes/{id}/export", s.tailoredExport},
		{"DELETE /v1/agent/tailored-resumes/{id}", s.tailoredDelete},
		{"GET /v1/agent/jobs/{id}/drafts", s.draftList},
		{"POST /v1/agent/jobs/{id}/drafts", s.draftCreate},
		{"PUT /v1/agent/jobs/{id}/drafts/{did}", s.draftUpdate},
		{"DELETE /v1/agent/jobs/{id}/drafts/{did}", s.draftDelete},
	} {
		mux.Handle(route.pattern, s.agentAccess("workflow", route.h))
	}
}

func (s *Server) agentProposeDeletion(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		JobIDs        []int64 `json:"job_ids"`
		ApplicationID int64   `json:"application_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	var deletion store.AgentDeletion
	if body.ApplicationID > 0 && len(body.JobIDs) == 0 {
		app, err := s.store.GetApplication(ctx, body.ApplicationID)
		if err != nil {
			return storeError(err, "Application")
		}
		deletion.Application = &store.JobDeletionPreview{
			JobID: app.JobID, ApplicationID: app.ID, PositionTitle: app.PositionTitle, CompanyName: app.CompanyName,
		}
	} else {
		if body.ApplicationID != 0 || len(body.JobIDs) > 20 {
			return validationFailed("Choose one Tracker record or up to 20 saved jobs.")
		}
		if err := checkJobBatchIDs("job_ids", body.JobIDs, false); err != nil {
			return err
		}
		slices.Sort(body.JobIDs)
		jobs, err := s.store.PreviewJobDeletion(ctx, body.JobIDs)
		if err != nil {
			return storeError(err, "Job")
		}
		deletion.Jobs = jobs
	}
	out, err := s.store.ProposeAgentDeletion(ctx, ctx.Value(agentIdentityKey{}).(int64), deletion)
	return writeAgentProposal(w, out, err)
}

func applyAgentDeletion(ctx context.Context, tx *store.Store, deletion *store.AgentDeletion) error {
	if deletion == nil {
		return validationFailed("This proposal has no deletion details.")
	}
	changed := conflict("The selected records changed. Decline the proposal and ask the agent to propose the deletion again.")
	if snapshot := deletion.Application; snapshot != nil {
		app, err := tx.GetApplication(ctx, snapshot.ApplicationID)
		if err != nil {
			return storeError(err, "Application")
		}
		if app.JobID != snapshot.JobID || app.CompanyName != snapshot.CompanyName || app.PositionTitle != snapshot.PositionTitle {
			return changed
		}
		return storeError(tx.DeleteApplication(ctx, app.ID), "Application")
	}
	var ids, linked []int64
	for _, row := range deletion.Jobs {
		ids = append(ids, row.JobID)
		if row.ApplicationID > 0 {
			linked = append(linked, row.ApplicationID)
		}
	}
	current, err := tx.PreviewJobDeletion(ctx, ids)
	if err != nil {
		return storeError(err, "Job")
	}
	if !slices.Equal(current, deletion.Jobs) {
		return changed
	}
	_, err = tx.BatchJobs(ctx, "delete", ids, linked, "")
	return storeError(err, "Job")
}
