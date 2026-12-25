package api

import (
	"net/http"
	"sort"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 104: "More like this" from a search result, matched deterministically
// against saved jobs only (search results themselves need backend work to be
// indexed). Token overlap on title plus a company match; no embedding model
// needed, so it works before one is downloaded.

func titleTokens(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(word) > 2 {
			out[word] = true
		}
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter, union := 0, 0
	for word := range a {
		if b[word] {
			inter++
		}
		union++
	}
	for word := range b {
		if !a[word] {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func moreLikeScore(queryTitle, queryCompany string, j models.Job) float64 {
	score := 0.7 * jaccard(titleTokens(queryTitle), titleTokens(j.PositionTitle))
	if strings.EqualFold(strings.TrimSpace(queryCompany), strings.TrimSpace(j.CompanyName)) && queryCompany != "" {
		score += 0.3
	}
	return score
}

// POST /v1/jobs/more-like {position_title, company_name}
func (s *Server) jobsMoreLike(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		PositionTitle string `json:"position_title"`
		CompanyName   string `json:"company_name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.PositionTitle) == "" {
		return validationError("position_title", "Name the posting to match")
	}
	list, err := s.store.ListJobs(r.Context(), store.JobFilter{Limit: 200})
	if err != nil {
		return storeError(err, "Jobs")
	}
	type scored struct {
		job   models.Job
		score float64
	}
	var out []scored
	for _, j := range list {
		if sc := moreLikeScore(body.PositionTitle, body.CompanyName, j); sc > 0 {
			out = append(out, scored{j, sc})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].score > out[j].score })
	if len(out) > 5 {
		out = out[:5]
	}
	resp := make([]map[string]any, 0, len(out))
	for _, o := range out {
		resp = append(resp, map[string]any{
			"id": o.job.ID, "company_name": o.job.CompanyName, "position_title": o.job.PositionTitle,
			"similarity": float64(int(o.score*1000+0.5)) / 1000,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"similar": resp})
	return nil
}
