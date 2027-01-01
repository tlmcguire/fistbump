package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// ReferenceInput is what a caller may set on a reference.
type ReferenceInput struct {
	Name           string
	Contact        string
	ResumeVersions []string
	Notes          string
}

func scanReference(row interface{ Scan(...any) error }) (models.Reference, error) {
	var r models.Reference
	var versionsJSON string
	err := row.Scan(&r.ID, &r.ApplicationID, &r.Name, &r.Contact, &versionsJSON, &r.Notes,
		&r.CreatedAt, &r.UpdatedAt, &r.CompanyName, &r.PositionTitle)
	if err != nil {
		return models.Reference{}, mapErr(err)
	}
	// the notes are a document: opened with the sealing key
	if r.Notes, err = openText(r.Notes); err != nil {
		return models.Reference{}, err
	}
	r.ResumeVersions = []string{}
	_ = json.Unmarshal([]byte(versionsJSON), &r.ResumeVersions)
	if r.ResumeVersions == nil {
		r.ResumeVersions = []string{}
	}
	return r, nil
}

func (s *Store) ListReferences(ctx context.Context, applicationID int64) ([]models.Reference, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT r.id, r.application_id, r.name, r.contact, r.resume_versions, r.notes, r.created_at, r.updated_at,
		 COALESCE(j.company_name, ''), COALESCE(j.position_title, '')
		 FROM "references" r JOIN applications a ON a.id = r.application_id LEFT JOIN jobs j ON j.id = a.job_id
		 WHERE r.application_id = ? ORDER BY r.name COLLATE NOCASE, r.id`, applicationID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.Reference{}
	for rows.Next() {
		r, err := scanReference(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, r)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) GetReference(ctx context.Context, id int64) (models.Reference, error) {
	r, err := scanReference(s.db.QueryRowContext(ctx,
		`SELECT r.id, r.application_id, r.name, r.contact, r.resume_versions, r.notes, r.created_at, r.updated_at,
		 COALESCE(j.company_name, ''), COALESCE(j.position_title, '')
		 FROM "references" r JOIN applications a ON a.id = r.application_id LEFT JOIN jobs j ON j.id = a.job_id
		 WHERE r.id = ?`, id))
	if err == sql.ErrNoRows {
		return models.Reference{}, ErrNotFound
	}
	return r, err
}

func (s *Store) CreateReference(ctx context.Context, applicationID int64, in ReferenceInput) (models.Reference, error) {
	versions, _ := json.Marshal(in.ResumeVersions)
	ts := now()
	notes, err := sealText(strings.TrimSpace(in.Notes))
	if err != nil {
		return models.Reference{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO "references" (application_id, name, contact, resume_versions, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, applicationID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Contact), string(versions), notes, ts, ts)
	if err != nil {
		return models.Reference{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return s.GetReference(ctx, id)
}

func (s *Store) UpdateReference(ctx context.Context, id int64, in ReferenceInput) (models.Reference, error) {
	versions, _ := json.Marshal(in.ResumeVersions)
	notes, err := sealText(strings.TrimSpace(in.Notes))
	if err != nil {
		return models.Reference{}, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE "references" SET name = ?, contact = ?, resume_versions = ?, notes = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(in.Name), strings.TrimSpace(in.Contact), string(versions), notes, now(), id)
	if err != nil {
		return models.Reference{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Reference{}, ErrNotFound
	}
	return s.GetReference(ctx, id)
}

func (s *Store) DeleteReference(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM "references" WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
