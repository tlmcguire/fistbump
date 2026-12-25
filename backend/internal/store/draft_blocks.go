package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

func scanBlock(row interface{ Scan(...any) error }) (models.DraftBlock, error) {
	var b models.DraftBlock
	err := row.Scan(&b.ID, &b.DraftID, &b.Kind, &b.Text, &b.Position, &b.CreatedAt, &b.UpdatedAt)
	return b, mapErr(err)
}

func (s *Store) ListDraftBlocks(ctx context.Context, draftID int64) ([]models.DraftBlock, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, draft_id, kind, text, position, created_at, updated_at FROM draft_blocks WHERE draft_id = ? ORDER BY position, id`, draftID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []models.DraftBlock{}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, mapErr(err)
		}
		out = append(out, b)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) CreateDraftBlock(ctx context.Context, draftID int64, kind, text string, position int) (models.DraftBlock, error) {
	ts := now()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO draft_blocks (draft_id, kind, text, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		draftID, kind, strings.TrimSpace(text), position, ts, ts)
	if err != nil {
		return models.DraftBlock{}, mapErr(err)
	}
	id, _ := res.LastInsertId()
	return scanBlock(s.db.QueryRowContext(ctx,
		`SELECT id, draft_id, kind, text, position, created_at, updated_at FROM draft_blocks WHERE id = ?`, id))
}

func (s *Store) UpdateDraftBlock(ctx context.Context, id int64, kind, text string, position *int) (models.DraftBlock, error) {
	var b models.DraftBlock
	if err := s.db.QueryRowContext(ctx, `SELECT id, draft_id, kind, text, position, created_at, updated_at FROM draft_blocks WHERE id = ?`, id).
		Scan(&b.ID, &b.DraftID, &b.Kind, &b.Text, &b.Position, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return models.DraftBlock{}, mapErr(err)
	}
	if kind != "" {
		b.Kind = kind
	}
	if text != "" {
		b.Text = strings.TrimSpace(text)
	}
	if position != nil {
		b.Position = *position
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE draft_blocks SET kind = ?, text = ?, position = ?, updated_at = ? WHERE id = ?`,
		b.Kind, b.Text, b.Position, now(), id); err != nil {
		return models.DraftBlock{}, mapErr(err)
	}
	return scanBlock(s.db.QueryRowContext(ctx,
		`SELECT id, draft_id, kind, text, position, created_at, updated_at FROM draft_blocks WHERE id = ?`, id))
}

func (s *Store) DeleteDraftBlock(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM draft_blocks WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AssembleDraftBlocks joins blocks in position order, separated by blank lines.
func AssembleDraftBlocks(blocks []models.DraftBlock) string {
	parts := []string{}
	for _, b := range blocks {
		if strings.TrimSpace(b.Text) != "" {
			parts = append(parts, strings.TrimSpace(b.Text))
		}
	}
	return strings.Join(parts, "\n\n")
}
