package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 25: the company view reads a company's whole local history in two exact
// (case-insensitive) name matches. Trashed jobs stay out; archived ones stay in, because
// the history keeps them and the response marks them.

// JobsForCompany returns saved jobs whose company name matches exactly, newest
// searched_at first, without the large text columns.
func (s *Store) JobsForCompany(ctx context.Context, name string) ([]models.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobListCols+` FROM jobs
		WHERE lower(company_name) = lower(?) AND trashed_at IS NULL
		ORDER BY searched_at DESC, id DESC`, strings.TrimSpace(name))
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	jobs := []models.Job{}
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, mapErr(rows.Err())
}

// ApplicationsForCompany returns every application — archived included — whose job's
// company matches exactly, newest updated first.
func (s *Store) ApplicationsForCompany(ctx context.Context, name string) ([]models.Application, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+appCols+appFrom+`
		WHERE lower(j.company_name) = lower(?)
		ORDER BY a.updated_at DESC, a.id DESC`, strings.TrimSpace(name))
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	apps := []models.Application{}
	for rows.Next() {
		app, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	return apps, mapErr(rows.Err())
}
