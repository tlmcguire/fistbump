package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/greenhouse"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
)

func catalogConnectorLink(link string) (source, board, id string) {
	if source, board, id, ok := ats.ParseLink(link); ok {
		return source, board, id
	}
	if board, id, err := lever.ParseLink(link); err == nil {
		return "lever", board, id
	}
	if board, id, err := ashby.ParseLink(link); err == nil {
		return "ashby", board, id
	}
	if board, id, err := greenhouse.ParseLink(link); err == nil {
		return "greenhouse", board, id
	}
	return "", "", ""
}

func (s *Server) verifyCatalogJob(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	listing, err := s.store.CatalogListing(ctx, id)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	status := "unknown"
	var checked bool
	if listing.CloseDate != nil && *listing.CloseDate < time.Now().UTC().Format(time.DateOnly) {
		status = "closed"
	} else {
		for _, link := range []string{listing.ApplyURL, listing.ListingURL} {
			source, board, externalID := catalogConnectorLink(link)
			if source == "" {
				continue
			}
			posting, err := s.fetchConnectorPosting(ctx, source, board, externalID)
			switch {
			case err == nil && posting.ExternalID != "":
				status, checked = "open", true
			case errors.Is(err, greenhouse.ErrorNotFound), errors.Is(err, lever.ErrorNotFound),
				errors.Is(err, ashby.ErrorNotFound), errors.Is(err, ats.ErrNotFound):
				status, checked = "closed", true
			case err != nil:
				return unavailable("The employer board could not be checked. The listing's previous status is unchanged.")
			}
			break
		}
	}
	if checked {
		if err := s.store.RecordCatalogVerification(ctx, listing, status); err != nil {
			return storeError(err, "Catalog listing")
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Status  string `json:"status"`
		Checked bool   `json:"checked_employer_board"`
	}{status, checked})
	return nil
}
