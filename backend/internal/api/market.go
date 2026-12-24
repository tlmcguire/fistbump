package api

import (
	"net/http"

	"github.com/tlmcguire/fistbump/backend/internal/market"
)

func (s *Server) marketPack(w http.ResponseWriter, r *http.Request) error {
	p, err := market.Load()
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": p.Version, "generated": p.Generated, "sources": p.Sources,
		"occupations": p.Occupations, "sectors": p.Sectors,
	})
	return nil
}

func (s *Server) marketOccupation(w http.ResponseWriter, r *http.Request) error {
	p, err := market.Load()
	if err != nil {
		return err
	}
	o := p.OccupationBySOC(r.PathValue("soc"))
	if o == nil {
		return notFound("occupation not in pack")
	}
	writeJSON(w, http.StatusOK, o)
	return nil
}

func (s *Server) marketSignals(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Title    string   `json:"title"`
		Text     string   `json:"text"`
		Location string   `json:"location"`
		Skills   []string `json:"skills"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	p, err := market.Load()
	if err != nil {
		return err
	}
	o := p.Map(body.Title, body.Text, body.Skills)
	var out map[string]any
	if o == nil {
		out = map[string]any{"mapped": false}
	} else {
		recent, prior, _ := s.store.MarketDemand(r.Context())
		out = map[string]any{
			"mapped": true, "soc": o.SOC, "title": o.Title,
			"seasonality":  market.SeasonalityLine(o),
			"compensation": market.CompensationLine(o, body.Location),
			"demand":       market.DemandLine(recent, prior),
			"source":       o.Source, "vintage": o.Vintage,
		}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) marketRefresh(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := s.store.SetMarketRefresh(r.Context(), body.Enabled); err != nil {
		return err
	}
	p, _ := market.Load()
	writeJSON(w, http.StatusOK, map[string]any{"enabled": body.Enabled, "version": p.Version, "generated": p.Generated})
	return nil
}
