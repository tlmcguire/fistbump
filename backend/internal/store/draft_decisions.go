package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// RecordDraftDecision stores an accept/reject/edit decision on a draft.
func (s *Store) RecordDraftDecision(ctx context.Context, draftID, jobID int64, kind, decision, editedText string) (models.DraftDecision, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO draft_decisions (draft_id, job_id, kind, decision, edited_text, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, draftID, jobID, kind, decision, strings.TrimSpace(editedText), now())
	if err != nil {
		return models.DraftDecision{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	var d models.DraftDecision
	err = s.db.QueryRowContext(ctx, `SELECT id, draft_id, job_id, kind, decision, edited_text, created_at FROM draft_decisions WHERE id = ?`, id).
		Scan(&d.ID, &d.DraftID, &d.JobID, &d.Kind, &d.Decision, &d.EditedText, &d.CreatedAt)
	return d, mapErr(err)
}

// DecisionCounts returns accept/reject/edit counts for one job and draft kind.
func (s *Store) DecisionCounts(ctx context.Context, jobID int64, kind string) (accepts, rejects, edits int, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(decision = 'accept'), 0), COALESCE(SUM(decision = 'reject'), 0), COALESCE(SUM(decision = 'edit'), 0)
		 FROM draft_decisions WHERE job_id = ? AND kind = ?`, jobID, kind).Scan(&accepts, &rejects, &edits)
	return accepts, rejects, edits, mapErr(err)
}

// BiasedTone returns a tone for new drafts of this kind, from past decisions:
// mostly rejected drafts get "brief", mostly accepted ones get "warm". Empty when
// there are fewer than two decisions (not enough signal).
func (s *Store) BiasedTone(ctx context.Context, jobID int64, kind string) string {
	accepts, rejects, _, err := s.DecisionCounts(ctx, jobID, kind)
	if err != nil || accepts+rejects < 2 {
		return ""
	}
	if rejects > accepts {
		return "brief"
	}
	return "warm"
}
