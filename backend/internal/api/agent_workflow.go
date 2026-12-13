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
	for _, route := range []struct {
		pattern string
		scope   string
		h       handlerFunc
	}{
		{"POST /v1/agent/alerts/inbox", store.AgentScopeSavedSearch, s.listJobAlertInbox},
		{"DELETE /v1/agent/alerts/inbox/{id}", store.AgentScopeSavedSearch, s.dismissJobAlert},
		{"GET /v1/agent/saved-search-schedules", store.AgentScopeSchedules, s.savedScheduleList},
		{"GET /v1/agent/saved-searches/{id}/schedule", store.AgentScopeSchedules, s.savedScheduleGet},
		{"PUT /v1/agent/saved-searches/{id}/schedule", store.AgentScopeSchedules, s.savedSchedulePut},
		{"GET /v1/agent/saved-searches", store.AgentScopeSavedSearch, s.savedSearchList},
		{"POST /v1/agent/saved-searches", store.AgentScopeSavedSearch, s.savedSearchCreate},
		{"POST /v1/agent/saved-searches/{id}/run", store.AgentScopeSavedSearch, s.agentRunSavedSearch},
		{"POST /v1/agent/semantic-search", store.AgentScopeSemanticSearch, s.agentSemanticSearch},
		{"POST /v1/agent/saved-searches/{id}/mark-seen", store.AgentScopeSavedSearch, s.savedSearchMarkSeen},
		{"DELETE /v1/agent/saved-searches/{id}", store.AgentScopeSavedSearch, s.savedSearchDelete},
		{"GET /v1/agent/jobs", store.AgentScopeJobs, s.jobList},
		{"POST /v1/agent/jobs", store.AgentScopeJobs, s.jobCreate},
		{"POST /v1/agent/jobs/parse", store.AgentScopeJobs, s.jobParse},
		{"POST /v1/agent/jobs/batch", store.AgentScopeJobs, s.jobBatch},
		{"POST /v1/agent/approvals/delete-records", store.AgentScopeDeleteReview, s.agentProposeDeletion},
		{"GET /v1/agent/jobs/{id}", store.AgentScopeJobs, s.jobGet},
		{"PUT /v1/agent/jobs/{id}", store.AgentScopeJobs, s.jobUpdate},
		{"POST /v1/agent/jobs/{id}/archive", store.AgentScopeJobs, s.jobArchive},
		{"POST /v1/agent/jobs/{id}/unarchive", store.AgentScopeJobs, s.jobUnarchive},
		{"POST /v1/agent/jobs/{id}/trash", store.AgentScopeJobs, s.jobTrash},
		{"POST /v1/agent/jobs/{id}/restore", store.AgentScopeJobs, s.jobRestore},
		{"POST /v1/agent/jobs/{id}/analyze", store.AgentScopeFit, s.jobAnalyze},
		{"GET /v1/agent/applications", store.AgentScopeTracker, s.appList},
		{"GET /v1/agent/applications/{id}", store.AgentScopeTracker, s.appGet},
		{"POST /v1/agent/applications", store.AgentScopeTracker, s.appCreate},
		{"PUT /v1/agent/applications/{id}", store.AgentScopeTracker, s.appUpdate},
		{"POST /v1/agent/applications/{id}/archive", store.AgentScopeTracker, s.appArchive},
		{"POST /v1/agent/applications/{id}/unarchive", store.AgentScopeTracker, s.appUnarchive},
		{"GET /v1/agent/applications/export", store.AgentScopeExport, s.appExportCSV},
		{"GET /v1/agent/applications/stats", store.AgentScopeTracker, s.appStats},
		{"GET /v1/agent/applications/{id}/ics", store.AgentScopeExport, s.appExportICS},
		{"POST /v1/agent/applications/bulk-status", store.AgentScopeTracker, s.appBulkStatus},
		{"POST /v1/agent/applications/bulk-archive", store.AgentScopeTracker, s.appBulkArchive},
		{"GET /v1/agent/events", store.AgentScopeCalendar, s.eventList},
		{"POST /v1/agent/events", store.AgentScopeCalendar, s.eventCreate},
		{"PUT /v1/agent/events/{id}", store.AgentScopeCalendar, s.eventUpdate},
		{"DELETE /v1/agent/events/{id}", store.AgentScopeCalendar, s.eventDelete},
		{"GET /v1/agent/resume", store.AgentScopeResumeRead, s.resumeGet},
		{"POST /v1/agent/resume/import", store.AgentScopeResumeEdit, s.resumeImport},
		{"POST /v1/agent/resume/import/apply", store.AgentScopeResumeEdit, s.resumeImportApply},
		{"PUT /v1/agent/resume/profile", store.AgentScopeResumeEdit, s.profilePut},
		{"POST /v1/agent/resume/experiences", store.AgentScopeResumeEdit, s.experienceCreate},
		{"PUT /v1/agent/resume/experiences/{id}", store.AgentScopeResumeEdit, s.experienceUpdate},
		{"DELETE /v1/agent/resume/experiences/{id}", store.AgentScopeResumeEdit, s.experienceDelete},
		{"POST /v1/agent/resume/education", store.AgentScopeResumeEdit, s.educationCreate},
		{"PUT /v1/agent/resume/education/{id}", store.AgentScopeResumeEdit, s.educationUpdate},
		{"DELETE /v1/agent/resume/education/{id}", store.AgentScopeResumeEdit, s.educationDelete},
		{"GET /v1/agent/resume/preview", store.AgentScopeResumeRead, s.resumePreview},
		{"GET /v1/agent/resume/audit", store.AgentScopeResumeRead, s.resumeAudit},
		{"POST /v1/agent/resume/export", store.AgentScopeExport, s.resumeExport},
		{"GET /v1/agent/resumes", store.AgentScopeResumeRead, s.resumeList},
		{"GET /v1/agent/resumes/{id}", store.AgentScopeResumeRead, s.resumeGetOne},
		{"POST /v1/agent/resumes", store.AgentScopeResumeEdit, s.resumeCreate},
		{"PUT /v1/agent/resumes/{id}", store.AgentScopeResumeEdit, s.resumeUpdate},
		{"DELETE /v1/agent/resumes/{id}", store.AgentScopeResumeEdit, s.resumeDelete},
		{"POST /v1/agent/revisions", store.AgentScopeTailor, s.revisionCreate},
		{"GET /v1/agent/revisions", store.AgentScopeTailor, s.revisionList},
		{"GET /v1/agent/revisions/{id}", store.AgentScopeTailor, s.revisionGet},
		{"POST /v1/agent/revisions/{id}/cancel", store.AgentScopeTailor, s.revisionCancel},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/accept", store.AgentScopeTailor, s.suggestionAccept},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/reject", store.AgentScopeTailor, s.suggestionReject},
		{"POST /v1/agent/revisions/{id}/suggestions/{sid}/edit", store.AgentScopeTailor, s.suggestionEdit},
		{"GET /v1/agent/tailored-library", store.AgentScopeTailor, s.tailoredLibrary},
		{"POST /v1/agent/tailored-resumes", store.AgentScopeTailor, s.tailoredCreate},
		{"GET /v1/agent/tailored-resumes/{id}", store.AgentScopeTailor, s.tailoredGet},
		{"GET /v1/agent/tailored-resumes/{id}/diff", store.AgentScopeTailor, s.tailoredDiff},
		{"PUT /v1/agent/tailored-resumes/{id}", store.AgentScopeTailor, s.tailoredUpdate},
		{"POST /v1/agent/tailored-resumes/{id}/export", store.AgentScopeExport, s.tailoredExport},
		{"DELETE /v1/agent/tailored-resumes/{id}", store.AgentScopeTailor, s.tailoredDelete},
		{"GET /v1/agent/jobs/{id}/drafts", store.AgentScopeDrafts, s.draftList},
		{"POST /v1/agent/jobs/{id}/drafts", store.AgentScopeDrafts, s.draftCreate},
		{"PUT /v1/agent/jobs/{id}/drafts/{did}", store.AgentScopeDrafts, s.draftUpdate},
		{"DELETE /v1/agent/jobs/{id}/drafts/{did}", store.AgentScopeDrafts, s.draftDelete},
	} {
		mux.Handle(route.pattern, s.agentAccess("", route.h, route.scope))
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
