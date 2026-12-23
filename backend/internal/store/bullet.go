package store

import (
	"context"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

const bulletCols = `id, text, skills, source, experience_id, uses, created_at, updated_at`

func scanBullet(row scanner) (models.Bullet, error) {
	var b models.Bullet
	var skills string
	err := row.Scan(&b.ID, &b.Text, &skills, &b.Source, &b.ExperienceID, &b.Uses, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return b, mapErr(err)
	}
	b.Skills = decodeList(skills)
	return b, nil
}

// ListBullets returns every bullet, most recently changed first.
func (s *Store) ListBullets(ctx context.Context) ([]models.Bullet, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+bulletCols+` FROM bullet_bank ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Bullet{}
	for rows.Next() {
		b, err := scanBullet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) GetBullet(ctx context.Context, id int64) (models.Bullet, error) {
	return scanBullet(s.db.QueryRowContext(ctx, `SELECT `+bulletCols+` FROM bullet_bank WHERE id = ?`, id))
}

// CreateBullet saves a bullet. ErrConflict means the same text (ignoring case) is already in the bank, or the
// experience does not exist.
func (s *Store) CreateBullet(ctx context.Context, text string, skills []string, source string, experienceID *int64) (models.Bullet, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO bullet_bank (text, skills, source, experience_id, created_at, updated_at)
  VALUES (?, ?, ?, ?, ?, ?)`, text, encodeList(skills), source, experienceID, now(), now())
	if err != nil {
		return models.Bullet{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetBullet(ctx, id)
}

// UpdateBullet changes a bullet's text and skills; its source, role and uses stay.
func (s *Store) UpdateBullet(ctx context.Context, id int64, text string, skills []string) (models.Bullet, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE bullet_bank SET text = ?, skills = ?, updated_at = ? WHERE id = ?`,
		text, encodeList(skills), now(), id)
	if err != nil {
		return models.Bullet{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Bullet{}, ErrNotFound
	}
	return s.GetBullet(ctx, id)
}

func (s *Store) DeleteBullet(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM bullet_bank WHERE id = ?`, id)
}

// InsertBulletSuggestion adds one pending suggestion to a finished revision and counts a use of the bullet, together.
// ErrNotFound means no such bullet; ErrConflict means the revision is not done.
func (s *Store) InsertBulletSuggestion(ctx context.Context, bulletID int64, sg models.Suggestion) (models.Suggestion, error) {
	var out models.Suggestion
	err := s.WithTx(ctx, func(tx *Store) error {
		var status string
		if err := tx.db.QueryRowContext(ctx, `SELECT status FROM revisions WHERE id = ?`, sg.RevisionID).Scan(&status); err != nil {
			return mapErr(err)
		}
		if status != "done" {
			return ErrConflict
		}
		res, err := tx.db.ExecContext(ctx, `UPDATE bullet_bank SET uses = uses + 1, updated_at = ? WHERE id = ?`, now(), bulletID)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := tx.insertSuggestions(ctx, sg.RevisionID, []models.Suggestion{sg}); err != nil {
			return err
		}
		var id int64
		if err := tx.db.QueryRowContext(ctx, `SELECT max(id) FROM suggestions WHERE revision_id = ?`, sg.RevisionID).Scan(&id); err != nil {
			return mapErr(err)
		}
		out, err = tx.GetSuggestion(ctx, sg.RevisionID, id)
		return err
	})
	return out, err
}
