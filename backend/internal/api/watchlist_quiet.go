package api

import (
	"net/http"
	"strconv"
	"time"
)

// Item 109: the quiet-company watchdog. GET /v1/watchlist/quiet reports, per
// watchlisted board, the newest posting seen locally and whether the board has been
// quiet for 30+ days (or longer, with ?days=). No external call is made.
// ?now= (RFC 3339) fixes "today" for tests and replays.
func (s *Server) watchlistQuiet(w http.ResponseWriter, r *http.Request) error {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			return validationError("days", "days must be from 1 to 3650")
		}
		days = n
	}
	now := time.Now().UTC()
	if v := r.URL.Query().Get("now"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return validationError("now", "now must be an RFC 3339 timestamp")
		}
		now = t
	}
	list, err := s.store.QuietWatchlist(r.Context(), now, days)
	if err != nil {
		return storeError(err, "Watchlist")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}
