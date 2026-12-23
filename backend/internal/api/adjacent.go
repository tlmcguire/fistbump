package api

import (
	"github.com/tlmcguire/fistbump/backend/internal/adjacent"
	"net/http"
	"time"
)

var adjacentTitles = map[string][]string{
	"15-2051": {"Data Scientist", "Machine Learning Engineer"},
	"15-1244": {"DevOps Engineer", "Systems Administrator"},
	"15-1253": {"Web Developer", "Frontend Developer"},
	"13-1161": {"Market Research Analyst", "UX Researcher"},
	"11-2021": {"Marketing Manager"},
}

func (s *Server) adjacentSuggestions(w http.ResponseWriter, r *http.Request) error {
	recent, prior, _ := s.store.AdjacentDemand(r.Context())
	var delta float64
	if prior > 0 {
		delta = float64(recent-prior) / float64(prior)
	}
	last, _ := s.store.LastAdjacentNudge(r.Context())
	var nudges []map[string]any
	for soc, titles := range adjacentTitles {
		matches, pay, _ := s.store.AdjacentFitMatches(r.Context(), titles)
		muted, _ := s.store.SuggestionMuted(r.Context(), soc)
		c := adjacent.Candidate{SOC: soc, Title: titles[0], Family: "technology", DemandDelta: delta, FitMatches: matches, MedianPay: pay, Source: "saved_search_runs", Vintage: "last 90 days"}
		if adjacent.Qualify(c, muted, last, time.Now(), false) {
			nudges = append(nudges, map[string]any{"soc": soc, "title": c.Title, "line": adjacent.NudgeLine(c), "demand_delta": delta, "fit_matches": matches, "median_pay": pay, "source": c.Source, "vintage": c.Vintage})
		}
	}
	if nudges == nil {
		nudges = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"nudges": nudges, "enabled": true})
	return nil
}

func (s *Server) adjacentMute(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		SOC  string `json:"soc"`
		Kind string `json:"kind"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Kind != "mute" && body.Kind != "not_now" {
		return validationError("kind", "kind must be mute or not_now")
	}
	if err := s.store.SetSuggestionMute(r.Context(), body.SOC, body.Kind); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"soc": body.SOC, "kind": body.Kind})
	return nil
}
