package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 52: career tracks. A track owns saved resumes through resumes.track_id; a tailored resume belongs to
// the track of its base resume, and to the default track (1) when it was built from the live master.

const DefaultTrackID = 1

// trackTailoredCount counts tailored resumes by track.
const trackSelect = `SELECT t.id, t.name, t.created_at,
  (SELECT COUNT(*) FROM resumes r WHERE r.track_id = t.id),
  (SELECT COUNT(*) FROM tailored_resumes tr LEFT JOIN resumes br ON br.id = tr.base_resume_id
     WHERE COALESCE(br.track_id, 1) = t.id)
  FROM career_tracks t`

func scanTrack(row scanner) (models.CareerTrack, error) {
	var t models.CareerTrack
	err := row.Scan(&t.ID, &t.Name, &t.CreatedAt, &t.ResumeCount, &t.TailoredCount)
	return t, mapErr(err)
}

func (s *Store) ListTracks(ctx context.Context) ([]models.CareerTrack, error) {
	rows, err := s.db.QueryContext(ctx, trackSelect+` ORDER BY t.id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.CareerTrack{}
	for rows.Next() {
		t, err := scanTrack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) GetTrack(ctx context.Context, id int64) (models.CareerTrack, error) {
	return scanTrack(s.db.QueryRowContext(ctx, trackSelect+` WHERE t.id = ?`, id))
}

// CreateTrack adds a track. A name already in use (any case) is an ErrConflict.
func (s *Store) CreateTrack(ctx context.Context, name string) (models.CareerTrack, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO career_tracks (name) VALUES (?)`, strings.TrimSpace(name))
	if err != nil {
		return models.CareerTrack{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetTrack(ctx, id)
}

func (s *Store) RenameTrack(ctx context.Context, id int64, name string) (models.CareerTrack, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE career_tracks SET name = ? WHERE id = ?`, strings.TrimSpace(name), id)
	if err != nil {
		return models.CareerTrack{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.CareerTrack{}, ErrNotFound
	}
	return s.GetTrack(ctx, id)
}

// DeleteTrack removes a track other than the default; its resumes move to the default track, so nothing is lost.
func (s *Store) DeleteTrack(ctx context.Context, id int64) error {
	if id == DefaultTrackID {
		return ErrConflict
	}
	return s.WithTx(ctx, func(tx *Store) error {
		if _, err := tx.GetTrack(ctx, id); err != nil {
			return err
		}
		if _, err := tx.db.ExecContext(ctx, `UPDATE resumes SET track_id = ? WHERE track_id = ?`, DefaultTrackID, id); err != nil {
			return mapErr(err)
		}
		_, err := tx.db.ExecContext(ctx, `DELETE FROM career_tracks WHERE id = ?`, id)
		return mapErr(err)
	})
}
