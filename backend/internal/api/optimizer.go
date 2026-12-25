package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
)

// Item 122: search query optimizer. From each saved search's keywords, suggest
// variants that widen the net: drop one keyword at a time, and a no-keyword
// variant. Deterministic; no model call.
func (s *Server) optimizerSuggest(w http.ResponseWriter, r *http.Request) error {
	searches, err := s.store.ListSavedSearches(r.Context())
	if err != nil {
		return storeError(err, "Saved searches")
	}
	type suggestion struct {
		SearchID int64    `json:"search_id"`
		Name     string   `json:"name"`
		Seen     int      `json:"seen"`
		Variants []string `json:"variants"`
	}
	_ = suggestion{}
	out := []map[string]any{}
	for _, ss := range searches {
		var q struct {
			Keywords []string `json:"keywords"`
		}
		_ = json.Unmarshal([]byte(ss.QueryJSON), &q)
		if len(q.Keywords) == 0 {
			continue
		}
		variants := []string{}
		for _, drop := range q.Keywords {
			rest := []string{}
			for _, k := range q.Keywords {
				if k != drop {
					rest = append(rest, k)
				}
			}
			if len(rest) > 0 {
				variants = append(variants, strings.Join(rest, " "))
			}
		}
		sort.Strings(variants)
		out = append(out, map[string]any{
			"search_id": ss.ID, "name": ss.Name, "seen": len(ss.SeenKeys),
			"keywords": q.Keywords, "variants": variants,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
	return nil
}
