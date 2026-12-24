package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMarketPackAndSignals(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	rec := apiJSON(t, s, http.MethodGet, "/v1/market/pack", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("pack status %d", rec.Code)
	}
	var pack struct {
		Version string `json:"version"`
	}
	json.NewDecoder(rec.Body).Decode(&pack)
	if pack.Version == "" {
		t.Fatal("pack version empty")
	}

	rec = apiJSON(t, s, http.MethodPost, "/v1/market/signals", map[string]any{"title": "Backend Engineer", "text": "go kubernetes", "location": "Seattle"})
	if rec.Code != http.StatusOK {
		t.Fatalf("signals status %d body %s", rec.Code, rec.Body.String())
	}
	var sig struct {
		Mapped bool   `json:"mapped"`
		SOC    string `json:"soc"`
	}
	json.NewDecoder(rec.Body).Decode(&sig)
	if !sig.Mapped || sig.SOC != "15-1252" {
		t.Fatalf("signals = %+v", sig)
	}

	rec = apiJSON(t, s, http.MethodGet, "/v1/market/occupation/15-1252", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("occupation status %d", rec.Code)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/market/occupation/99-9999", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown soc status %d, want 404", rec.Code)
	}
}
