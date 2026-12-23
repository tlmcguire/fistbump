package store

import (
	"context"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// MoveStageFromEmail applies a stage move the user accepted from an email suggestion (item 48). The move
// is logged as an ordinary status event, so response-rate analytics and the timeline read it like any
// other, plus a separate event that keeps the evidence (the matched phrase and the subject).
func (s *Store) MoveStageFromEmail(ctx context.Context, id int64, status, evidence string) (models.Application, error) {
	old, err := s.GetApplication(ctx, id)
	if err != nil {
		return models.Application{}, err
	}
	err = s.WithTx(ctx, func(tx *Store) error {
		if err := tx.setStatus(ctx, id, status); err != nil {
			return err
		}
		if old.Status != status {
			if err := tx.AddApplicationEvent(ctx, id, AppEventStatus, old.Status+" → "+status, ""); err != nil {
				return err
			}
		}
		return tx.AddApplicationEvent(ctx, id, AppEventEmail, evidence, "")
	})
	if err != nil {
		return models.Application{}, err
	}
	return s.GetApplication(ctx, id)
}
