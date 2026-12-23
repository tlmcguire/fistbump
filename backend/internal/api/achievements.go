package api

import (
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/achievements"
)

// achievementList handles GET /v1/achievements: the milestone catalog evaluated against what is already
// stored. Nothing is written; the earned date is the earliest date the data supports.
func (s *Server) achievementList(w http.ResponseWriter, r *http.Request) error {
	facts, err := s.store.AchievementFacts(r.Context())
	if err != nil {
		return storeError(err, "Achievements")
	}
	writeJSON(w, http.StatusOK, achievements.Compute(facts))
	return nil
}
