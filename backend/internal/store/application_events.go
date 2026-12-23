package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// The kinds of application_events rows. Events are written server-side only, in the same
// transaction as the change they describe, so the log cannot drift from what actually happened.
const (
	AppEventCreated         = "created"
	AppEventStatus          = "status"
	AppEventNotes           = "notes"
	AppEventResumeAttached  = "resume_attached"
	AppEventPDFExported     = "pdf_exported"
	AppEventNextStep        = "next_step"
	AppEventArchived        = "archived"
	AppEventRestored        = "restored"
	AppEventKitExported     = "kit_exported"
	AppEventEmail           = "email_suggestion" // a stage move the user accepted from a suggestion read out of an email (item 48)
	AppEventRejectionReason = "rejection_reason"
)

// AddApplicationEvent appends one event to an application's activity log. It runs on whatever
// handle the store carries, so a bulk call inside a transaction writes its events on the same
// connection as the change.
func (s *Store) AddApplicationEvent(ctx context.Context, applicationID int64, kind, detail, batchID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO application_events (application_id, kind, detail, batch_id, created_at)
  VALUES (?, ?, ?, ?, ?)`, applicationID, kind, detail, batchID, now())
	return mapErr(err)
}

// ListApplicationEvents returns one application's events, oldest first.
func (s *Store) ListApplicationEvents(ctx context.Context, applicationID int64) ([]models.ApplicationEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, application_id, kind, detail, batch_id, created_at
  FROM application_events WHERE application_id = ? ORDER BY id`, applicationID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.ApplicationEvent{}
	for rows.Next() {
		var e models.ApplicationEvent
		if err := rows.Scan(&e.ID, &e.ApplicationID, &e.Kind, &e.Detail, &e.BatchID, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}

// AllApplicationEvents returns every event in the log, oldest first. The volume is tiny (the plan
// keeps it to dozens per application), so the stats aggregation takes one pass instead of one
// query per application.
func (s *Store) AllApplicationEvents(ctx context.Context) ([]models.ApplicationEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, application_id, kind, detail, batch_id, created_at
  FROM application_events ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.ApplicationEvent{}
	for rows.Next() {
		var e models.ApplicationEvent
		if err := rows.Scan(&e.ID, &e.ApplicationID, &e.Kind, &e.Detail, &e.BatchID, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}

// NewBatchID makes the identifier shared by every event one bulk operation writes, so the
// timeline can group them ("bulk: moved to Applied (5 applications)").
func NewBatchID() string {
	return fmt.Sprintf("bulk-%d", time.Now().UnixNano())
}

// appEventDiff is one change described as an event.
type appEventDiff struct {
	kind   string
	detail string
}

// applicationDiffEvents compares the stored application with the incoming row and describes every
// change as an event: stage moves, notes, resume attaches and removals, next-step dates and PDF
// exports. Resume ids are named with their version label when the resume exists.
func (s *Store) applicationDiffEvents(ctx context.Context, old, next models.Application) ([]appEventDiff, error) {
	out := []appEventDiff{}
	if old.Status != next.Status {
		out = append(out, appEventDiff{AppEventStatus, old.Status + " → " + next.Status})
	}
	if !sameString(old.Notes, next.Notes) {
		detail := ""
		if next.Notes != nil {
			detail = strings.TrimSpace(*next.Notes)
		}
		if detail == "" {
			detail = "(cleared)"
		}
		out = append(out, appEventDiff{AppEventNotes, detail})
	}
	if !sameID(old.BaseResumeID, next.BaseResumeID) {
		out = append(out, appEventDiff{AppEventResumeAttached, s.resumeDetail(ctx, "Base resume", next.BaseResumeID)})
	}
	if !sameID(old.TailoredResumeID, next.TailoredResumeID) {
		out = append(out, appEventDiff{AppEventResumeAttached, s.resumeDetail(ctx, "Tailored resume", next.TailoredResumeID)})
	}
	if !sameString(old.NextStepDate, next.NextStepDate) {
		detail := "(cleared)"
		if next.NextStepDate != nil {
			detail = *next.NextStepDate
		}
		out = append(out, appEventDiff{AppEventNextStep, detail})
	}
	if !sameString(old.RejectionReason, next.RejectionReason) {
		detail := "(cleared)"
		if next.RejectionReason != nil {
			detail = *next.RejectionReason
		}
		out = append(out, appEventDiff{AppEventRejectionReason, detail})
	} else if !sameString(old.RejectionNote, next.RejectionNote) {
		// The note's text is the person's own and stays out of the log; only the fact it changed.
		detail := "note updated"
		if next.RejectionNote == nil {
			detail = "note cleared"
		}
		out = append(out, appEventDiff{AppEventRejectionReason, detail})
	}
	exported := next.ExportedPDFPath != nil && *next.ExportedPDFPath != ""
	hadExport := old.ExportedPDFPath != nil && *old.ExportedPDFPath != ""
	if exported && !hadExport {
		out = append(out, appEventDiff{AppEventPDFExported, ""})
	}
	return out, nil
}

// resumeDetail names the resume an application points at: its version label when the row exists,
// otherwise its id. A removed resume (nil id) says so.
func (s *Store) resumeDetail(ctx context.Context, label string, id *int64) string {
	if id == nil {
		return label + " removed"
	}
	var version string
	if err := s.db.QueryRowContext(ctx, `SELECT version_label FROM resumes WHERE id = ?`, *id).Scan(&version); err == nil && version != "" {
		return label + ": " + version
	}
	return fmt.Sprintf("%s #%d", label, *id)
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
