package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 49: a short reflection after each interview, tied to one application and one calendar interview.
// Everything stays local; the notes feed the interview prep pack and the JSON export.

const maxReflectionText = 4000

type reflectionBody struct {
	EventID   int64  `json:"event_id"`
	Rating    int    `json:"rating"`
	Asked     string `json:"asked"`
	HowItWent string `json:"how_it_went"`
	Study     string `json:"study"`
}

func readReflection(b reflectionBody) (store.ReflectionInput, error) {
	if b.Rating < 0 || b.Rating > 5 {
		return store.ReflectionInput{}, validationError("rating", "The rating is from 1 to 5")
	}
	for field, v := range map[string]string{"asked": b.Asked, "how_it_went": b.HowItWent, "study": b.Study} {
		if len(v) > maxReflectionText {
			return store.ReflectionInput{}, validationError(field, "That note is too long")
		}
	}
	if b.Rating == 0 && strings.TrimSpace(b.Asked+b.HowItWent+b.Study) == "" {
		return store.ReflectionInput{}, validationError("how_it_went", "Write something about how it went")
	}
	return store.ReflectionInput{Rating: b.Rating, Asked: b.Asked, HowItWent: b.HowItWent, Study: b.Study}, nil
}

// GET /v1/applications/{id}/reflections
func (s *Server) reflectionList(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	list, err := s.store.ListReflections(r.Context(), id)
	if err != nil {
		return storeError(err, "Reflection")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// POST /v1/applications/{id}/reflections: the event must be an interview on this application's job, and
// has at most one reflection.
func (s *Server) reflectionCreate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b reflectionBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readReflection(b)
	if err != nil {
		return err
	}
	app, err := s.store.GetApplication(r.Context(), id)
	if err != nil {
		return storeError(err, "Application")
	}
	if b.EventID < 1 {
		return validationError("event_id", "Choose which interview this is about")
	}
	ev, err := s.store.GetEvent(r.Context(), b.EventID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return validationError("event_id", "That interview is not on the calendar")
		}
		return storeError(err, "Event")
	}
	if ev.Kind != "interview" || ev.JobID == nil || *ev.JobID != app.JobID {
		return validationError("event_id", "Pick an interview planned for this job")
	}
	out, err := s.store.CreateReflection(r.Context(), id, ev, in)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			return conflict("This interview already has a reflection")
		}
		return storeError(err, "Reflection")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// PUT /v1/reflections/{id}: the interview it belongs to cannot change.
func (s *Server) reflectionUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b reflectionBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readReflection(b)
	if err != nil {
		return err
	}
	out, err := s.store.UpdateReflection(r.Context(), id, in)
	if err != nil {
		return storeError(err, "Reflection")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// DELETE /v1/reflections/{id}
func (s *Server) reflectionDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteReflection(r.Context(), id); err != nil {
		return storeError(err, "Reflection")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// reflectionsSection renders the user's own past notes for the interview prep pack: the lessons and study
// items from earlier interviews at the same company. Empty when there are none. The text is the user's,
// quoted as written.
func reflectionsSection(list []models.Reflection) string {
	var b strings.Builder
	for _, r := range list {
		if strings.TrimSpace(r.Study+r.Asked+r.HowItWent) == "" {
			continue
		}
		title := r.EventTitle
		if title == "" {
			title = "Interview"
		}
		when := r.EventAt
		if len(when) >= 10 {
			when = when[:10]
		}
		role := ""
		if r.PositionTitle != "" {
			role = " (" + r.PositionTitle + ")"
		}
		rating := ""
		if r.Rating > 0 {
			rating = " — went " + strconv.Itoa(r.Rating) + "/5"
		}
		fmt.Fprintf(&b, "\n### %s%s, %s%s\n", title, role, when, rating)
		if t := strings.TrimSpace(r.Asked); t != "" {
			b.WriteString("- Asked: " + oneLine(t) + "\n")
		}
		if t := strings.TrimSpace(r.HowItWent); t != "" {
			b.WriteString("- How it went: " + oneLine(t) + "\n")
		}
		if t := strings.TrimSpace(r.Study); t != "" {
			b.WriteString("- To study: " + oneLine(t) + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "## Your Notes From Past Interviews" + b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
