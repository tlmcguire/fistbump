package store

import (
	"context"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// AllJobsForSources returns every job row, trashed ones included, without the description and raw
// text. Source attribution (item 84) needs the source of jobs behind tracked applications even
// after the job is trashed, and the skill lists to score fit. One query, no filtering, no limit.
func (s *Store) AllJobsForSources(ctx context.Context) ([]models.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+jobListCols+` FROM jobs ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, mapErr(rows.Err())
}
