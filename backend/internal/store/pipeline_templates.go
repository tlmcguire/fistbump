package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// TemplateInput is what a caller may set on a pipeline template.
type TemplateInput struct {
	Name    string
	JobType string
	Stages  []string
}

func scanTemplate(row interface{ Scan(...any) error }) (models.PipelineTemplate, error) {
	var t models.PipelineTemplate
	var stagesJSON string
	err := row.Scan(&t.ID, &t.Name, &t.JobType, &stagesJSON, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return models.PipelineTemplate{}, mapErr(err)
	}
	t.Stages = []string{}
	if err := json.Unmarshal([]byte(stagesJSON), &t.Stages); err != nil {
		return models.PipelineTemplate{}, mapErr(err)
	}
	if t.Stages == nil {
		t.Stages = []string{}
	}
	return t, nil
}

func (s *Store) GetPipelineTemplate(ctx context.Context, id int64) (models.PipelineTemplate, error) {
	t, err := scanTemplate(s.db.QueryRowContext(ctx,
		`SELECT id, name, job_type, stages, created_at, updated_at FROM pipeline_templates WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return models.PipelineTemplate{}, ErrNotFound
	}
	return t, err
}

func (s *Store) ListPipelineTemplates(ctx context.Context) ([]models.PipelineTemplate, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, job_type, stages, created_at, updated_at FROM pipeline_templates ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.PipelineTemplate{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, t)
	}
	return out, mapErr(rows.Err())
}

func stagesJSON(stages []string) string {
	b, _ := json.Marshal(stages)
	return string(b)
}

func (s *Store) CreatePipelineTemplate(ctx context.Context, in TemplateInput) (models.PipelineTemplate, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO pipeline_templates (name, job_type, stages, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.JobType), stagesJSON(in.Stages), ts, ts)
	if err != nil {
		return models.PipelineTemplate{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetPipelineTemplate(ctx, id)
}

func (s *Store) UpdatePipelineTemplate(ctx context.Context, id int64, in TemplateInput) (models.PipelineTemplate, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE pipeline_templates SET name = ?, job_type = ?, stages = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.JobType), stagesJSON(in.Stages), now(), id)
	if err != nil {
		return models.PipelineTemplate{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.PipelineTemplate{}, ErrNotFound
	}
	return s.GetPipelineTemplate(ctx, id)
}

func (s *Store) DeletePipelineTemplate(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM pipeline_templates WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
