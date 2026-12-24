package store

import (
	"context"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// SetOfferDeadline sets (or clears, with an empty value) the decision deadline on an application.
func (s *Store) SetOfferDeadline(ctx context.Context, id int64, deadline *string) (models.Application, error) {
	var v any
	if deadline != nil && strings.TrimSpace(*deadline) != "" {
		v = *deadline
	}
	res, err := s.db.ExecContext(ctx, `UPDATE applications SET offer_deadline = ?, updated_at = ? WHERE id = ?`, v, now(), id)
	if err != nil {
		return models.Application{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.Application{}, ErrNotFound
	}
	return s.GetApplication(ctx, id)
}

// ListOffers returns every Offered application, soonest deadline first (deadlines
// first, then most recently updated).
func (s *Store) ListOffers(ctx context.Context) ([]models.Application, error) {
	apps, err := s.ListApplications(ctx, ApplicationFilter{Status: "Offered", Archived: "include"})
	if err != nil {
		return nil, err
	}
	// ListApplications orders by updated_at; stable-sort deadlines ahead.
	for i := 0; i < len(apps); i++ {
		for j := i + 1; j < len(apps); j++ {
			if apps[j].OfferDeadline != nil && apps[i].OfferDeadline == nil {
				apps[i], apps[j] = apps[j], apps[i]
			} else if apps[i].OfferDeadline != nil && apps[j].OfferDeadline != nil && *apps[j].OfferDeadline < *apps[i].OfferDeadline {
				apps[i], apps[j] = apps[j], apps[i]
			}
		}
	}
	return apps, nil
}
