package api

import (
	"errors"
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 107: record accept/reject/edit decisions on drafts. Past decisions bias
// the tone of future drafts of the same kind for the same job.

var draftDecisions = map[string]bool{"accept": true, "reject": true, "edit": true}

// POST /v1/drafts/{id}/decision
func (s *Server) draftDecision(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Decision   string `json:"decision"`
		EditedText string `json:"edited_text"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if !draftDecisions[body.Decision] {
		return validationError("decision", "decision must be accept, reject or edit")
	}
	draft, err := s.store.GetDraftByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return validationError("id", "unknown draft")
		}
		return storeError(err, "Draft")
	}
	out, err := s.store.RecordDraftDecision(r.Context(), id, draft.JobID, draft.Kind, body.Decision, body.EditedText)
	if err != nil {
		return storeError(err, "Draft decision")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}
