package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

const answerSelect = `SELECT a.id, a.question, a.tags, a.created_at, a.updated_at, v.version, v.body
  FROM answers a JOIN answer_versions v ON v.answer_id = a.id
   AND v.version = (SELECT MAX(version) FROM answer_versions WHERE answer_id = a.id)`

func scanAnswer(row scanner) (models.Answer, error) {
	var a models.Answer
	var tags string
	err := row.Scan(&a.ID, &a.Question, &tags, &a.CreatedAt, &a.UpdatedAt, &a.Version, &a.Body)
	if err != nil {
		return a, mapErr(err)
	}
	a.Tags = []string{}
	_ = json.Unmarshal([]byte(tags), &a.Tags)
	return a, nil
}

// ListAnswers returns every answer at its latest version, most recently changed first.
func (s *Store) ListAnswers(ctx context.Context) ([]models.Answer, error) {
	rows, err := s.db.QueryContext(ctx, answerSelect+` ORDER BY a.updated_at DESC, a.id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Answer{}
	for rows.Next() {
		a, err := scanAnswer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

// GetAnswer returns one answer with all its versions.
func (s *Store) GetAnswer(ctx context.Context, id int64) (models.Answer, error) {
	a, err := scanAnswer(s.db.QueryRowContext(ctx, answerSelect+` WHERE a.id = ?`, id))
	if err != nil {
		return a, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT version, body, created_at FROM answer_versions WHERE answer_id = ? ORDER BY version DESC`, id)
	if err != nil {
		return a, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var v models.AnswerVersion
		if err := rows.Scan(&v.Version, &v.Body, &v.CreatedAt); err != nil {
			return a, mapErr(err)
		}
		a.Versions = append(a.Versions, v)
	}
	return a, mapErr(rows.Err())
}

func encodeTags(tags []string) string {
	if tags == nil {
		tags = []string{}
	}
	b, _ := json.Marshal(tags)
	return string(b)
}

// CreateAnswer saves a new answer as version 1.
func (s *Store) CreateAnswer(ctx context.Context, question string, tags []string, body string) (models.Answer, error) {
	var id int64
	err := s.WithTx(ctx, func(tx *Store) error {
		res, err := tx.db.ExecContext(ctx, `INSERT INTO answers (question, tags, created_at, updated_at) VALUES (?, ?, ?, ?)`,
			question, encodeTags(tags), now(), now())
		if err != nil {
			return mapErr(err)
		}
		id, _ = res.LastInsertId()
		_, err = tx.db.ExecContext(ctx, `INSERT INTO answer_versions (answer_id, version, body, created_at) VALUES (?, 1, ?, ?)`, id, body, now())
		return mapErr(err)
	})
	if err != nil {
		return models.Answer{}, err
	}
	return s.GetAnswer(ctx, id)
}

// UpdateAnswer changes the question and tags in place. A body that differs from the latest version is saved as
// a new version; the older ones are kept.
func (s *Store) UpdateAnswer(ctx context.Context, id int64, question string, tags []string, body string) (models.Answer, error) {
	err := s.WithTx(ctx, func(tx *Store) error {
		var latest sql.NullString
		var version int
		if err := tx.db.QueryRowContext(ctx, `SELECT version, body FROM answer_versions WHERE answer_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&version, &latest); err != nil {
			return mapErr(err)
		}
		if _, err := tx.db.ExecContext(ctx, `UPDATE answers SET question = ?, tags = ?, updated_at = ? WHERE id = ?`, question, encodeTags(tags), now(), id); err != nil {
			return mapErr(err)
		}
		if strings.TrimSpace(latest.String) != strings.TrimSpace(body) {
			_, err := tx.db.ExecContext(ctx, `INSERT INTO answer_versions (answer_id, version, body, created_at) VALUES (?, ?, ?, ?)`, id, version+1, body, now())
			return mapErr(err)
		}
		return nil
	})
	if err != nil {
		return models.Answer{}, err
	}
	return s.GetAnswer(ctx, id)
}

func (s *Store) DeleteAnswer(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM answers WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
