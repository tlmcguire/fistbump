package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// InterviewPrep is one stored prep pack: the content JSON built when an application moved to
// Interviewing (060_interview_preps.sql). It is a snapshot of what was known at build time.
type InterviewPrep struct {
	ApplicationID int64
	JobID         int64
	GeneratedAt   string
	Content       string
}

// GetInterviewPrep returns the stored pack for an application, or sql.ErrNoRows when there is
// none yet.
func (s *Store) GetInterviewPrep(ctx context.Context, applicationID int64) (InterviewPrep, error) {
	var p InterviewPrep
	err := s.db.QueryRowContext(ctx,
		`SELECT application_id, job_id, generated_at, content FROM interview_preps WHERE application_id = ?`,
		applicationID).Scan(&p.ApplicationID, &p.JobID, &p.GeneratedAt, &p.Content)
	return p, err
}

// UpsertInterviewPrep stores the pack for an application, replacing any earlier one.
func (s *Store) UpsertInterviewPrep(ctx context.Context, applicationID, jobID int64, content string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO interview_preps (application_id, job_id, generated_at, content) VALUES (?, ?, ?, ?)
		ON CONFLICT(application_id) DO UPDATE SET
		  job_id = excluded.job_id,
		  generated_at = excluded.generated_at,
		  content = excluded.content`,
		applicationID, jobID, time.Now().UTC().Format(stampLayout), content)
	return err
}

// EnsureInterviewPrep stores the pack only when the application has none, so a repeated stage
// change never rebuilds or rewrites an existing pack.
func (s *Store) EnsureInterviewPrep(ctx context.Context, applicationID, jobID int64, content string) error {
	_, err := s.GetInterviewPrep(ctx, applicationID)
	if err == nil {
		return nil // a pack already exists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return s.UpsertInterviewPrep(ctx, applicationID, jobID, content)
}
