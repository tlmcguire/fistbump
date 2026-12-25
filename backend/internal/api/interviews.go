package api

import (
	"net/http"
	"time"
)

// Item 121: timezone-safe interview scheduling.
func (s *Server) interviewCreate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		StartsAt        string `json:"starts_at"` // RFC3339 UTC
		Timezone        string `json:"timezone"`  // IANA name, e.g. America/New_York
		DurationMinutes int    `json:"duration_minutes"`
		Label           string `json:"label"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	t, err := time.Parse(time.RFC3339, body.StartsAt)
	if err != nil {
		return validationError("starts_at", "starts_at must be RFC3339")
	}
	if _, err := time.LoadLocation(body.Timezone); err != nil {
		return validationError("timezone", "timezone must be an IANA name")
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	out, err := s.store.CreateInterview(r.Context(), id, t.UTC().Format(time.RFC3339), body.Timezone, body.DurationMinutes, body.Label)
	if err != nil {
		return storeError(err, "Interview")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) interviewList(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	list, err := s.store.ListInterviews(r.Context(), id)
	if err != nil {
		return storeError(err, "Interviews")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// GET /v1/interviews/next: the next interview with local display + prep countdown.
func (s *Server) interviewNext(w http.ResponseWriter, r *http.Request) error {
	i, ok, err := s.store.NextInterview(r.Context())
	if err != nil {
		return storeError(err, "Interview")
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"interview": nil})
		return nil
	}
	start, _ := time.Parse(time.RFC3339, i.StartsAt)
	local := start.In(time.Local).Format("2006-01-02 15:04")
	hours := int(time.Until(start).Hours())
	writeJSON(w, http.StatusOK, map[string]any{
		"interview": i, "local_display": local, "hours_left": hours,
		"prep": hours > 24,
	})
	return nil
}
