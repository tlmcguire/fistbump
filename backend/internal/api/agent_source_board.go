package api

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/connectors/ats"
	"github.com/tlmcguire/fistbump/backend/internal/connectors/feeds"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

var relayBoardPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func (s *Server) agentListSources(w http.ResponseWriter, r *http.Request) error {
	boards, err := s.store.WatchlistedBoards(r.Context())
	if err != nil {
		return storeError(err, "Watchlist")
	}
	sources := []string{"greenhouse", "lever", "ashby"}
	sources = append(sources, ats.Sources...)
	for _, key := range []string{"remotive", "arbeitnow", "himalayas", "usajobs", "adzuna"} {
		if feeds.Is(key) {
			sources = append(sources, key)
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Sources   []string `json:"sources"`
		Watchlist []string `json:"watchlist"`
	}{append(sources, "catalog"), boards})
	return nil
}

func decodeSourceBoard(w http.ResponseWriter, r *http.Request, share bool) (store.CatalogListing, error) {
	var body struct {
		Source string `json:"source"`
		Board  string `json:"board"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return store.CatalogListing{}, err
	}
	source := strings.ToLower(strings.TrimSpace(body.Source))
	board := strings.ToLower(strings.TrimSpace(body.Board))
	communitySources := []string{"greenhouse", "lever", "ashby"}
	if !slices.Contains(communitySources, source) && (share || !ats.Is(source)) {
		return store.CatalogListing{}, validationError("source", "Use a supported applicant tracking system.")
	}
	valid := sourceBoardPattern.MatchString(board)
	if share || source == "greenhouse" || ats.Is(source) {
		valid = relayBoardPattern.MatchString(board)
	}
	if !valid {
		return store.CatalogListing{}, validationError("board", "Use a valid public company board identifier.")
	}
	return store.CatalogListing{
		NativeSource: source, NativeBoard: board, PositionTitle: source + ":" + board,
	}, nil
}

func (s *Server) agentWatchBoard(w http.ResponseWriter, r *http.Request) error {
	board, err := decodeSourceBoard(w, r, false)
	if err != nil {
		return err
	}
	if err := s.store.WatchBoard(r.Context(), board.PositionTitle); err != nil {
		return storeError(err, "Watchlist")
	}
	writeJSON(w, http.StatusOK, struct {
		Board string `json:"board"`
	}{board.PositionTitle})
	return nil
}

func (s *Server) agentProposeWatchBoard(w http.ResponseWriter, r *http.Request) error {
	board, err := decodeSourceBoard(w, r, false)
	if err != nil {
		return err
	}
	return s.proposeAgentApproval(w, r, "watch_board", board)
}

func (s *Server) agentProposeShareBoard(w http.ResponseWriter, r *http.Request) error {
	board, err := decodeSourceBoard(w, r, true)
	if err != nil {
		return err
	}
	return s.proposeAgentApproval(w, r, "share_board", board)
}
