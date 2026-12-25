package api

import (
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 119: structured cover-letter blocks.
var blockKinds = map[string]bool{"greeting": true, "pitch": true, "evidence": true, "close": true}

func (s *Server) draftBlockList(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.store.GetDraftByID(r.Context(), id); err != nil {
		return storeError(err, "Draft")
	}
	list, err := s.store.ListDraftBlocks(r.Context(), id)
	if err != nil {
		return storeError(err, "Draft blocks")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) draftBlockCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		DraftID  int64  `json:"draft_id"`
		Kind     string `json:"kind"`
		Text     string `json:"text"`
		Position *int   `json:"position"`
		AnswerID *int64 `json:"answer_id"` // pull the block text from the answers library (item 54)
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if !blockKinds[body.Kind] {
		return validationError("kind", "kind must be greeting, pitch, evidence or close")
	}
	if body.DraftID == 0 {
		return validationError("draft_id", "draft_id is required")
	}
	if body.AnswerID != nil {
		a, err := s.store.GetAnswer(r.Context(), *body.AnswerID)
		if err != nil {
			return storeError(err, "Answer")
		}
		body.Text = a.Body
	}
	if strings.TrimSpace(body.Text) == "" {
		return validationError("text", "Give the block some text (or an answer_id)")
	}
	pos := 0
	if body.Position != nil {
		pos = *body.Position
	} else if existing, err := s.store.ListDraftBlocks(r.Context(), body.DraftID); err == nil {
		pos = len(existing)
	}
	out, err := s.store.CreateDraftBlock(r.Context(), body.DraftID, body.Kind, body.Text, pos)
	if err != nil {
		return storeError(err, "Draft block")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) draftBlockUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Kind     string `json:"kind"`
		Text     string `json:"text"`
		Position *int   `json:"position"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Kind != "" && !blockKinds[body.Kind] {
		return validationError("kind", "kind must be greeting, pitch, evidence or close")
	}
	out, err := s.store.UpdateDraftBlock(r.Context(), id, body.Kind, body.Text, body.Position)
	if err != nil {
		return storeError(err, "Draft block")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) draftBlockDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteDraftBlock(r.Context(), id); err != nil {
		return storeError(err, "Draft block")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// POST /v1/drafts/blocks/assemble {draft_id} -> the blocks joined in order.
func (s *Server) draftBlockAssemble(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		DraftID int64 `json:"draft_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	list, err := s.store.ListDraftBlocks(r.Context(), body.DraftID)
	if err != nil {
		return storeError(err, "Draft blocks")
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft_id": body.DraftID, "content": store.AssembleDraftBlocks(list)})
	return nil
}
