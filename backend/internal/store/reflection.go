package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// ReflectionInput is what a caller may set on a reflection.
type ReflectionInput struct {
	Rating    int
	Asked     string
	HowItWent string
	Study     string
}

const reflectionColumns = `r.id, r.application_id, r.event_id, r.event_title, r.event_at, r.rating, r.asked, r.how_it_went, r.study,
	r.created_at, r.updated_at, COALESCE(j.company_name, ''), COALESCE(j.position_title, '')`

const reflectionFrom = ` FROM interview_reflections r
	JOIN applications a ON a.id = r.application_id
	LEFT JOIN jobs j ON j.id = a.job_id`

func scanReflection(row interface{ Scan(...any) error }) (models.Reflection, error) {
	var r models.Reflection
	err := row.Scan(&r.ID, &r.ApplicationID, &r.EventID, &r.EventTitle, &r.EventAt, &r.Rating, &r.Asked, &r.HowItWent, &r.Study,
		&r.CreatedAt, &r.UpdatedAt, &r.CompanyName, &r.PositionTitle)
	return r, err
}

func (s *Store) GetReflection(ctx context.Context, id int64) (models.Reflection, error) {
	r, err := scanReflection(s.db.QueryRowContext(ctx, `SELECT `+reflectionColumns+reflectionFrom+` WHERE r.id = ?`, id))
	if err != nil {
		return models.Reflection{}, mapErr(err)
	}
	return r, nil
}

// ListReflections returns one application's reflections, newest interview first.
func (s *Store) ListReflections(ctx context.Context, applicationID int64) ([]models.Reflection, error) {
	return s.queryReflections(ctx, `SELECT `+reflectionColumns+reflectionFrom+` WHERE r.application_id = ? ORDER BY r.event_at DESC, r.id DESC`, applicationID)
}

// ListCompanyReflections returns reflections from every application at the same company (case-insensitive),
// newest first, for the interview prep pack. An empty company matches nothing.
func (s *Store) ListCompanyReflections(ctx context.Context, company string, limit int) ([]models.Reflection, error) {
	company = strings.TrimSpace(company)
	if company == "" {
		return []models.Reflection{}, nil
	}
	return s.queryReflections(ctx, `SELECT `+reflectionColumns+reflectionFrom+` WHERE LOWER(TRIM(j.company_name)) = LOWER(?)
		ORDER BY r.event_at DESC, r.id DESC LIMIT ?`, company, limit)
}

func (s *Store) queryReflections(ctx context.Context, q string, args ...any) ([]models.Reflection, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Reflection{}
	for rows.Next() {
		r, err := scanReflection(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, r)
	}
	return out, mapErr(rows.Err())
}

// CreateReflection stores the note for one interview. The event's title and start are copied in. A second
// reflection for the same event fails with a conflict.
func (s *Store) CreateReflection(ctx context.Context, applicationID int64, ev models.Event, in ReflectionInput) (models.Reflection, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO interview_reflections
		(application_id, event_id, event_title, event_at, rating, asked, how_it_went, study, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		applicationID, ev.ID, ev.Title, ev.StartsAt, in.Rating, strings.TrimSpace(in.Asked), strings.TrimSpace(in.HowItWent), strings.TrimSpace(in.Study), ts, ts)
	if err != nil {
		return models.Reflection{}, mapErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Reflection{}, mapErr(err)
	}
	return s.GetReflection(ctx, id)
}

func (s *Store) UpdateReflection(ctx context.Context, id int64, in ReflectionInput) (models.Reflection, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE interview_reflections SET rating = ?, asked = ?, how_it_went = ?, study = ?, updated_at = ? WHERE id = ?`,
		in.Rating, strings.TrimSpace(in.Asked), strings.TrimSpace(in.HowItWent), strings.TrimSpace(in.Study), now(), id)
	if err != nil {
		return models.Reflection{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Reflection{}, ErrNotFound
	}
	return s.GetReflection(ctx, id)
}

func (s *Store) DeleteReflection(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM interview_reflections WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
