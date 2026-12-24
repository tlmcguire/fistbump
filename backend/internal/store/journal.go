package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// JournalInput is what a caller may set on a journal entry.
type JournalInput struct {
	Outcome  string
	Feedback string
	Lessons  string
}

const journalCols = `j.id, j.application_id, j.event_id, j.event_title, j.event_at, j.outcome, j.feedback, j.lessons,
	j.created_at, j.updated_at, COALESCE(jj.company_name, ''), COALESCE(jj.position_title, '')`

const journalFrom = ` FROM interview_journal j
	JOIN applications a ON a.id = j.application_id
	LEFT JOIN jobs jj ON jj.id = a.job_id`

func scanJournal(row interface{ Scan(...any) error }) (models.JournalEntry, error) {
	var e models.JournalEntry
	err := row.Scan(&e.ID, &e.ApplicationID, &e.EventID, &e.EventTitle, &e.EventAt, &e.Outcome,
		&e.Feedback, &e.Lessons, &e.CreatedAt, &e.UpdatedAt, &e.CompanyName, &e.PositionTitle)
	return e, err
}

func (s *Store) GetJournalEntry(ctx context.Context, id int64) (models.JournalEntry, error) {
	e, err := scanJournal(s.db.QueryRowContext(ctx, `SELECT `+journalCols+journalFrom+` WHERE j.id = ?`, id))
	if err != nil {
		return models.JournalEntry{}, mapErr(err)
	}
	return e, nil
}

// ListJournal returns one application's journal entries, newest interview first.
func (s *Store) ListJournal(ctx context.Context, applicationID int64) ([]models.JournalEntry, error) {
	return s.queryJournal(ctx, `SELECT `+journalCols+journalFrom+` WHERE j.application_id = ? ORDER BY j.event_at DESC, j.id DESC`, applicationID)
}

// ListCompanyJournal returns journal entries from every application at the same company
// (case-insensitive), newest first, for the interview prep pack.
func (s *Store) ListCompanyJournal(ctx context.Context, company string, limit int) ([]models.JournalEntry, error) {
	company = strings.TrimSpace(company)
	if company == "" {
		return []models.JournalEntry{}, nil
	}
	return s.queryJournal(ctx, `SELECT `+journalCols+journalFrom+` WHERE LOWER(TRIM(jj.company_name)) = LOWER(?)
		ORDER BY j.event_at DESC, j.id DESC LIMIT ?`, company, limit)
}

func (s *Store) queryJournal(ctx context.Context, q string, args ...any) ([]models.JournalEntry, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.JournalEntry{}
	for rows.Next() {
		e, err := scanJournal(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, e)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) CreateJournalEntry(ctx context.Context, applicationID int64, ev models.Event, in JournalInput) (models.JournalEntry, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO interview_journal
		(application_id, event_id, event_title, event_at, outcome, feedback, lessons, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		applicationID, ev.ID, ev.Title, ev.StartsAt, in.Outcome, strings.TrimSpace(in.Feedback), strings.TrimSpace(in.Lessons), ts, ts)
	if err != nil {
		return models.JournalEntry{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.JournalEntry{}, mapErr(err)
	}
	return s.GetJournalEntry(ctx, id)
}

func (s *Store) UpdateJournalEntry(ctx context.Context, id int64, in JournalInput) (models.JournalEntry, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE interview_journal SET outcome = ?, feedback = ?, lessons = ?, updated_at = ? WHERE id = ?`,
		in.Outcome, strings.TrimSpace(in.Feedback), strings.TrimSpace(in.Lessons), now(), id)
	if err != nil {
		return models.JournalEntry{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.JournalEntry{}, ErrNotFound
	}
	return s.GetJournalEntry(ctx, id)
}

func (s *Store) DeleteJournalEntry(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM interview_journal WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
