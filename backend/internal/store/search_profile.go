package store

import (
	"context"
	"errors"
)

type SearchProfile struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	QueryJSON string `json:"query_json"`
	Version   int64  `json:"version"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

const searchProfileColumns = "id, name, query_json, version, created_at, updated_at"

func scanSearchProfile(row scanner) (SearchProfile, error) {
	var p SearchProfile
	err := row.Scan(&p.ID, &p.Name, &p.QueryJSON, &p.Version, &p.CreatedAt, &p.UpdatedAt)
	return p, mapErr(err)
}

func (s *Store) SearchProfiles(ctx context.Context) ([]SearchProfile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+searchProfileColumns+` FROM search_profiles ORDER BY name, id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []SearchProfile{}
	for rows.Next() {
		profile, err := scanSearchProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, profile)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) CreateSearchProfile(ctx context.Context, p SearchProfile) (SearchProfile, error) {
	stamp := now()
	return scanSearchProfile(s.db.QueryRowContext(ctx, `INSERT INTO search_profiles (name, query_json, created_at, updated_at)
		VALUES (?, ?, ?, ?) RETURNING `+searchProfileColumns, p.Name, p.QueryJSON, stamp, stamp))
}

func (s *Store) UpdateSearchProfile(ctx context.Context, p SearchProfile) (SearchProfile, error) {
	out, err := scanSearchProfile(s.db.QueryRowContext(ctx, `UPDATE search_profiles
		SET name = ?, query_json = ?, updated_at = ?, version = version + 1
		WHERE id = ? AND version = ? RETURNING `+searchProfileColumns, p.Name, p.QueryJSON, now(), p.ID, p.Version))
	if errors.Is(err, ErrNotFound) {
		return out, ErrConflict
	}
	return out, err
}

func (s *Store) DeleteSearchProfile(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM search_profiles WHERE id = ?`, id)
}
