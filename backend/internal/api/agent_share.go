package api

import (
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Server) agentProposeShare(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		PublicURL string `json:"public_url"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	listing, err := s.store.CatalogListing(r.Context(), id)
	if err != nil {
		return storeError(err, "Catalog listing")
	}
	source, _ := url.Parse(listing.ListingURL)
	if source != nil && isExternalHost(source.Hostname(), "joinhandshake.com") {
		return validationFailed("Handshake imports stay private. Import a separate public employer posting to share it with the community.")
	}
	candidate := strings.TrimSpace(body.PublicURL)
	if candidate == "" {
		candidate = listing.ListingURL
	}
	publicURL, err := canonicalCatalogURL(candidate)
	if err != nil {
		return err
	}
	parsed, err := url.Parse(publicURL)
	if err != nil || len(publicURL) > 500 || parsed.RawQuery != "" || parsed.Path == "/" ||
		isExternalHost(parsed.Hostname(), "joinhandshake.com") {
		return validationError("public_url", "Use a public job or employer application link with a path and no query parameters.")
	}
	if listing.CloseDate != nil && *listing.CloseDate < time.Now().UTC().Format(time.DateOnly) {
		return conflict("This listing's closing date has passed.")
	}
	// Store only what the user can approve for sharing. Posting text stays in the private catalog.
	listing.ListingURL, listing.RawText, listing.ImportedAt = publicURL, "", ""
	listing.ApplyURL, listing.DiscoverySource = "", ""
	return s.proposeAgentApproval(w, r, "share_listing", listing)
}

func (s *Server) agentSharePayload(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	listing, err := s.store.ApprovedCommunityListing(r.Context(), id)
	if err != nil {
		return storeError(err, "Approved community submission")
	}
	w.Header().Set("Cache-Control", "no-store")
	if listing.NativeSource != "" && listing.NativeBoard != "" {
		writeJSON(w, http.StatusOK, struct {
			Boards []string `json:"boards"`
		}{[]string{listing.NativeSource + ":" + listing.NativeBoard}})
		return nil
	}
	writeJSON(w, http.StatusOK, struct {
		MetadataOnly  bool    `json:"metadata_only"`
		ListingURL    string  `json:"listing_url"`
		CompanyName   string  `json:"company_name"`
		PositionTitle string  `json:"position_title"`
		Location      string  `json:"location,omitempty"`
		WorkMode      string  `json:"work_mode,omitempty"`
		ClosesAt      *string `json:"closes_at,omitempty"`
	}{true, listing.ListingURL, listing.CompanyName, listing.PositionTitle, listing.Location, listing.WorkMode, listing.CloseDate})
	return nil
}

func (s *Server) agentShareReceipt(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Status string `json:"status"`
		ID     string `json:"id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Status != "queued" && body.Status != "known" {
		return validationError("status", "The community relay must accept the submission.")
	}
	if source, token, ok := strings.Cut(body.ID, ":"); ok {
		if (source != "greenhouse" && source != "lever" && source != "ashby") || !relayBoardPattern.MatchString(token) {
			return validationError("id", "The community relay returned an invalid board.")
		}
	} else if _, err := hex.DecodeString(body.ID); err != nil || len(body.ID) != 16 {
		return validationError("id", "The community relay returned an invalid listing ID.")
	}
	out, err := s.store.RecordCommunityReceipt(r.Context(), id, body.Status, body.ID)
	if err != nil {
		return storeError(err, "Approved community submission")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
