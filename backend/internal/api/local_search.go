package api

import (
	"net/http"
	"strconv"
	"strings"
)

// searchLocal handles GET /v1/search/local: instant search over the person's own saved jobs and
// application history (round 5). The FTS5 indexes (059_local_search.sql) are kept in sync by
// triggers on their source tables; the ranking is deterministic BM25 — no model and no network,
// so it works offline. 422 when q is missing, blank or over-long.
func (s *Server) searchLocal(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		return validationError("q", "q is required")
	}
	if len(q) > 200 {
		return validationError("q", "q is too long")
	}
	limit := 20
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			return validationError("limit", "limit must be 1 to 50")
		}
		limit = n
	}
	jobs, apps, err := s.store.SearchLocal(r.Context(), q, limit)
	if err != nil {
		return storeError(err, "Search")
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs, "applications": apps})
	return nil
}
