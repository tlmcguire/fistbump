package api

import (
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func (s *Server) agentProposeImport(w http.ResponseWriter, r *http.Request) error {
	listing, save, err := decodeCatalogImport(w, r)
	if err != nil {
		return err
	}
	if listing.CollectionID > 0 {
		collection, err := s.store.CatalogCollection(r.Context(), listing.CollectionID)
		if err != nil {
			return storeError(err, "Collection")
		}
		listing.CollectionName = collection.Name
	}
	action := "import"
	if save {
		action = "import_and_save"
	}
	return s.proposeAgentApproval(w, r, action, listing)
}

// A group contains only private catalog imports and optional saves.
func (s *Server) agentProposeImportBatch(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		RequestKey string               `json:"request_key"`
		Listings   []catalogImportInput `json:"listings"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	key := strings.TrimSpace(body.RequestKey)
	if key == "" || len(key) > 120 {
		return validationError("request_key", "Provide a request key of up to 120 bytes and reuse it for retries.")
	}
	if len(body.Listings) == 0 || len(body.Listings) > maxAgentCatalogBatch {
		return validationError("listings", "Propose between 1 and 20 listings at a time.")
	}
	seen := map[string]bool{}
	items := make([]store.AgentImportProposal, 0, len(body.Listings))
	for _, input := range body.Listings {
		listing, err := normalizeCatalogImport(input)
		if err != nil {
			return err
		}
		if seen[listing.ListingURL] {
			return validationError("listings", "Each listing can appear only once in the batch.")
		}
		seen[listing.ListingURL] = true
		items = append(items, store.AgentImportProposal{Listing: listing, Save: input.SaveJob})
	}
	ctx := r.Context()
	out, err := s.store.ProposeAgentImportBatch(ctx, ctx.Value(agentIdentityKey{}).(int64), key, items)
	switch {
	case errors.Is(err, store.ErrConflict):
		return conflict("This request key is already in use for a different set of listings. Use the original listings or a new key.")
	case errors.Is(err, store.ErrApprovalLimit):
		return conflict("The approval inbox does not have room for this batch. Review pending proposals and try again.")
	case err != nil:
		return storeError(err, "Agent approval batch")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentProposeSave(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	listing, err := s.store.CatalogListing(r.Context(), id)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	return s.proposeAgentApproval(w, r, "save", listing)
}

func (s *Server) proposeAgentApproval(w http.ResponseWriter, r *http.Request, action string, listing store.CatalogListing) error {
	connection := r.Context().Value(agentIdentityKey{}).(int64)
	out, err := s.store.ProposeAgentApproval(r.Context(), connection, action, listing)
	return writeAgentProposal(w, out, err)
}

func writeAgentProposal(w http.ResponseWriter, out store.AgentApproval, err error) error {
	switch {
	case errors.Is(err, store.ErrApprovalLimit):
		return &apiError{Status: http.StatusTooManyRequests, Code: "approval_inbox_full", Message: "Review existing proposals in Fistbump before sending more."}
	case errors.Is(err, store.ErrNotFound):
		return unauthorized()
	case err != nil:
		return storeError(err, "Agent approval")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentApprovalStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	connection := r.Context().Value(agentIdentityKey{}).(int64)
	out, err := s.store.AgentApprovalStatus(r.Context(), connection, id)
	if err != nil {
		return storeError(err, "Agent approval")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentApprovalCount(w http.ResponseWriter, r *http.Request) error {
	count, err := s.store.PendingAgentApprovalCount(r.Context())
	if err != nil {
		return storeError(err, "Agent approvals")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		Count int `json:"count"`
	}{count})
	return nil
}

func (s *Server) agentApprovalList(w http.ResponseWriter, r *http.Request) error {
	out, err := s.store.PendingAgentApprovals(r.Context())
	if err != nil {
		return storeError(err, "Agent approvals")
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) agentApproveOrDecline(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Decision != "approve" && body.Decision != "decline" {
		return validationError("decision", "Approve or decline the proposal.")
	}
	ctx := r.Context()
	out, err := s.store.DecideAgentApproval(ctx, id, body.Decision == "approve",
		func(tx *store.Store, action string, details store.ApprovalPayload) (int64, int64, error) {
			listing := details.CatalogListing
			switch action {
			case "delete_records":
				return 0, 0, applyAgentDeletion(ctx, tx, details.Deletion)
			case "share_listing", "share_board":
				return listing.ID, 0, nil
			case "watch_board":
				return 0, 0, storeError(tx.WatchBoard(ctx, listing.PositionTitle), "Watchlist")
			}
			if action == "save" && listing.NativeSource != "" {
				job, err := s.saveSourceSnapshot(ctx, tx, listing)
				return 0, job.ID, err
			}
			if action == "save" {
				current, err := tx.CatalogListing(ctx, listing.ID)
				if err != nil {
					return 0, 0, storeError(err, "Catalog listing")
				}
				if !reflect.DeepEqual(current, listing) {
					return 0, 0, conflict("This listing changed after the proposal was created. Decline this proposal and ask the agent to propose it again.")
				}
			} else {
				imported, err := tx.ImportIntoCollection(ctx, listing)
				if listing.CollectionID > 0 && (errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrConflict)) {
					return 0, 0, conflict("The collection was renamed or removed. Decline this proposal and ask the agent to send a new one.")
				}
				if err != nil {
					return 0, 0, storeError(err, "Catalog listing")
				}
				listing.ID = imported.ID
			}
			if action == "import" {
				return listing.ID, 0, nil
			}
			job, err := s.saveCatalogListing(ctx, tx, listing)
			return listing.ID, job.ID, err
		})
	if errors.Is(err, store.ErrNotFound) {
		return conflict("This proposal is no longer pending. Refresh the inbox.")
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
