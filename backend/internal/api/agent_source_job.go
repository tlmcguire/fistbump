package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ashby"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/lever"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

type sourceJobKey struct {
	Source     string `json:"source"`
	Board      string `json:"board"`
	ExternalID string `json:"external_id"`
}

var sourceBoardPattern = regexp.MustCompile(`^[a-z0-9_-][a-z0-9_.-]{0,63}$`)

func decodeSourceJobKey(w http.ResponseWriter, r *http.Request) (sourceJobKey, error) {
	var key sourceJobKey
	if err := decodeJSON(w, r, &key); err != nil {
		return key, err
	}
	key.Source = strings.ToLower(strings.TrimSpace(key.Source))
	key.Board = strings.ToLower(strings.TrimSpace(key.Board))
	key.ExternalID = strings.TrimSpace(key.ExternalID)
	if key.Source == "greenhouse" {
		return key, validateIDs(key.Board, key.ExternalID)
	}
	if key.Source != "lever" && key.Source != "ashby" && !ats.Is(key.Source) && !feeds.Is(key.Source) {
		return key, validationError("source", "Use the source returned by a native job search.")
	}
	if feeds.Is(key.Source) {
		key.Board = key.Source
	} else if !sourceBoardPattern.MatchString(key.Board) {
		return key, validationError("board", "Use the board returned by a native job search.")
	}
	if key.ExternalID == "" || len(key.ExternalID) > 500 {
		return key, validationError("external_id", "Use the job ID returned by a native job search.")
	}
	return key, nil
}

func (s *Server) readSourceJob(w http.ResponseWriter, r *http.Request) (store.CatalogListing, error) {
	key, err := decodeSourceJobKey(w, r)
	if err != nil {
		return store.CatalogListing{}, err
	}
	p, err := s.fetchConnectorPosting(r.Context(), key.Source, key.Board, key.ExternalID)
	if err != nil {
		switch {
		case errors.Is(err, ats.ErrNotFound), errors.Is(err, lever.ErrorNotFound), errors.Is(err, ashby.ErrorNotFound):
			return store.CatalogListing{}, notFound("The job is closed or its result is no longer cached. Search again for current results.")
		default:
			return store.CatalogListing{}, greenhouseError(err)
		}
	}
	p.Source, p.Board, p.ExternalID = key.Source, key.Board, key.ExternalID
	j := s.jobFromPosting(p)
	if err := checkJob(&j); err != nil {
		return store.CatalogListing{}, err
	}
	return store.CatalogListing{
		NativeSource: key.Source, NativeBoard: key.Board, NativeID: key.ExternalID,
		CompanyName: j.CompanyName, PositionTitle: j.PositionTitle, ListingURL: stringValue(j.ListingURL),
		CompanyURL: j.CompanyURL, Location: stringValue(j.Location), WorkMode: stringValue(j.WorkMode),
		RawText: stringValue(j.RawText), CloseDate: j.CloseDate,
	}, nil
}

func (s *Server) agentGetSourceJob(w http.ResponseWriter, r *http.Request) error {
	listing, err := s.readSourceJob(w, r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, listing)
	return nil
}

func (s *Server) agentProposeSourceSave(w http.ResponseWriter, r *http.Request) error {
	listing, err := s.readSourceJob(w, r)
	if err != nil {
		return err
	}
	return s.proposeAgentApproval(w, r, "save", listing)
}

func (s *Server) agentSaveSourceJob(w http.ResponseWriter, r *http.Request) error {
	listing, err := s.readSourceJob(w, r)
	if err != nil {
		return err
	}
	job, err := s.saveSourceSnapshot(r.Context(), s.store, listing)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, job)
	return nil
}

func (s *Server) saveSourceSnapshot(ctx context.Context, st *store.Store, listing store.CatalogListing) (models.Job, error) {
	j := s.jobFromPosting(connectors.Posting{
		Source: listing.NativeSource, Board: listing.NativeBoard, ExternalID: listing.NativeID,
		CompanyName: listing.CompanyName, PositionTitle: listing.PositionTitle, ListingURL: listing.ListingURL,
		CompanyURL: listing.CompanyURL, Location: listing.Location, RawText: listing.RawText,
	})
	j.WorkMode, j.CloseDate = &listing.WorkMode, listing.CloseDate
	if err := checkJob(&j); err != nil {
		return models.Job{}, err
	}
	out, _, err := st.SaveConnectorJob(ctx, j, false)
	if err != nil {
		return models.Job{}, storeError(err, "Job")
	}
	if out.TrashedAt != nil || out.ArchivedAt != nil {
		return models.Job{}, conflict("You already saved this job. Restore it from the saved jobs archive or trash.")
	}
	return out, nil
}
