package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Items 110 and 112: offers are applications in the Offered stage. Deadlines give
// a countdown; the negotiation sheet is generated deterministically from the
// posting's pay range and the application's history.

type offerView struct {
	models.Application
	DaysLeft *int `json:"days_left,omitempty"` // whole days until offer_deadline; negative = past
}

// GET /v1/offers
func (s *Server) offerList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListOffers(r.Context())
	if err != nil {
		return storeError(err, "Offers")
	}
	now := time.Now()
	out := make([]offerView, 0, len(list))
	for _, a := range list {
		v := offerView{Application: a}
		if a.OfferDeadline != nil {
			if d, err := time.ParseInLocation("2006-01-02", *a.OfferDeadline, time.Local); err == nil {
				days := int(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).Sub(d).Hours() / -24)
				v.DaysLeft = &days
			}
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// PUT /v1/offers/{id}/deadline {deadline: "YYYY-MM-DD" | null}
func (s *Server) offerDeadline(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Deadline *string `json:"deadline"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Deadline != nil {
		if _, err := time.Parse("2006-01-02", *body.Deadline); err != nil {
			return validationError("deadline", "deadline must be a date (YYYY-MM-DD)")
		}
	}
	out, err := s.store.SetOfferDeadline(r.Context(), id, body.Deadline)
	if err != nil {
		return storeError(err, "Offer deadline")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /v1/offers/{id}/negotiation-sheet
func (s *Server) negotiationSheet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	app, err := s.store.GetApplication(r.Context(), id)
	if err != nil {
		return storeError(err, "Application")
	}
	if app.Status != "Offered" {
		return validationError("status", "Negotiation sheets are for offers (status Offered)")
	}
	job, err := s.store.GetJob(r.Context(), app.JobID)
	if err != nil {
		return storeError(err, "Job")
	}
	// Counter range: 10-20% above the posted top when known, else a plain ask.
	var counterMin, counterMax *int64
	basis := "no pay range was posted for this role"
	if job.PayMax != nil {
		lo, hi := *job.PayMax*110/100, *job.PayMax*120/100
		counterMin, counterMax = &lo, &hi
		basis = "the posted pay range"
	}
	// Median of other offers' tops, for leverage context.
	var tops []int64
	if offers, err := s.store.ListOffers(r.Context()); err == nil {
		for _, o := range offers {
			if o.ID == id {
				continue
			}
			if oj, err := s.store.GetJob(r.Context(), o.JobID); err == nil && oj.PayMax != nil {
				tops = append(tops, *oj.PayMax)
			}
		}
	}
	median := int64(0)
	if len(tops) > 0 {
		for i := 0; i < len(tops); i++ {
			for j := i + 1; j < len(tops); j++ {
				if tops[j] < tops[i] {
					tops[i], tops[j] = tops[j], tops[i]
				}
			}
		}
		median = tops[len(tops)/2]
	}
	leverage := []string{}
	if median > 0 && counterMin != nil && *counterMin < median {
		leverage = append(leverage, "Other offers you hold top out at a median of $"+formatMoney(median)+"; anchor above that.")
	}
	if app.DateApplied != nil {
		leverage = append(leverage, "You applied on "+*app.DateApplied+"; a long courtship is leverage, not a weakness.")
	}
	if app.OfferDeadline != nil {
		leverage = append(leverage, "The decision deadline is "+*app.OfferDeadline+". Do not answer before your counter is written.")
	}
	script := []string{
		"Thank you — the role and the team are exactly what I was looking for.",
		"Based on the market for this role, I am looking for a base of $" + counterMinStr(counterMin, counterMax) + " plus the usual benefits.",
		"If that base works, I would like to confirm this week. If not, what would it take to get there?",
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"application_id": app.ID, "company": app.CompanyName, "position": app.PositionTitle,
		"counter_min": counterMin, "counter_max": counterMax, "basis": basis,
		"median_other_offers": median, "leverage": leverage, "script": script,
	})
	return nil
}

func counterMinStr(min, max *int64) string {
	if min == nil {
		return "10-20% above the posted range"
	}
	return formatMoney(*min) + "–" + formatMoney(*max)
}

func formatMoney(n int64) string { return "$" + strconv.FormatInt(n, 10) }
