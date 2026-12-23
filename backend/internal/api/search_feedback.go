package api

import (
	"net/http"
	"strings"
)

// Item 45: explicit relevance feedback on search results. A vote says "more like this" or "fewer
// like this" about one listing, keyed by the listing's stable identity (VoteKey). It is stored
// locally and applied to the next run of a relevance search, so the ranking learns what the
// person wants without any model and without anything leaving this computer. Polarity 0 clears
// the vote, so the listing ranks as if never answered; a vote never hides a listing.

// searchFeedback records, replaces or clears one relevance vote.
func (s *Server) searchFeedback(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Key      string `json:"key"`
		Polarity int    `json:"polarity"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	key := strings.TrimSpace(body.Key)
	if key == "" {
		return validationError("key", "Name the listing the vote is for.")
	}
	if len(key) > 200 {
		return validationError("key", "The listing key is too long.")
	}
	switch body.Polarity {
	case 1, -1:
		if err := s.store.SetSearchFeedback(r.Context(), key, body.Polarity); err != nil {
			return storeError(err, "Search feedback")
		}
	case 0:
		if err := s.store.DeleteSearchFeedback(r.Context(), key); err != nil {
			return storeError(err, "Search feedback")
		}
	default:
		return validationError("polarity", "Polarity must be 1 (more like this), -1 (fewer) or 0 (clear the vote).")
	}
	writeJSON(w, http.StatusOK, struct {
		Key  string `json:"key"`
		Vote int    `json:"vote"`
	}{key, body.Polarity})
	return nil
}
