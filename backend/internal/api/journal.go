package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 129: an outcome journal per interview event — what happened, the feedback, and
// lessons for the next round. Distinct from reflections (item 49). Local only; lessons
// feed the interview prep pack and the JSON export.

const maxJournalText = 4000

var journalOutcomes = map[string]bool{
	"advanced": true, "rejected": true, "no_response": true, "withdrawn": true, "other": true,
}

type journalBody struct {
	EventID  int64  `json:"event_id"`
	Outcome  string `json:"outcome"`
	Feedback string `json:"feedback"`
	Lessons  string `json:"lessons"`
}

func readJournal(b journalBody) (store.JournalInput, error) {
	if !journalOutcomes[b.Outcome] {
		return store.JournalInput{}, validationError("outcome", "outcome must be advanced, rejected, no_response, withdrawn or other")
	}
	for field, v := range map[string]string{"feedback": b.Feedback, "lessons": b.Lessons} {
		if len(v) > maxJournalText {
			return store.JournalInput{}, validationError(field, "That note is too long")
		}
	}
	if strings.TrimSpace(b.Feedback+b.Lessons) == "" {
		return store.JournalInput{}, validationError("feedback", "Write the feedback or a lesson")
	}
	return store.JournalInput{Outcome: b.Outcome, Feedback: b.Feedback, Lessons: b.Lessons}, nil
}

// GET /v1/applications/{id}/journal
func (s *Server) journalList(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if _, err := s.store.GetApplication(r.Context(), id); err != nil {
		return storeError(err, "Application")
	}
	list, err := s.store.ListJournal(r.Context(), id)
	if err != nil {
		return storeError(err, "Journal")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

// POST /v1/applications/{id}/journal: the event must be an interview on this application's job.
func (s *Server) journalCreate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b journalBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readJournal(b)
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
	out, err := s.store.CreateJournalEntry(r.Context(), id, ev, in)
	if err != nil {
		return storeError(err, "Journal")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// PUT /v1/journal/{id}: the interview it belongs to cannot change.
func (s *Server) journalUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var b journalBody
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	in, err := readJournal(b)
	if err != nil {
		return err
	}
	out, err := s.store.UpdateJournalEntry(r.Context(), id, in)
	if err != nil {
		return storeError(err, "Journal")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// DELETE /v1/journal/{id}
func (s *Server) journalDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteJournalEntry(r.Context(), id); err != nil {
		return storeError(err, "Journal")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// journalSection renders past journal lessons for the interview prep pack: feedback and
// lessons from earlier interviews at the same company. Empty when there are none.
func journalSection(list []models.JournalEntry) string {
	var b strings.Builder
	for _, e := range list {
		if strings.TrimSpace(e.Feedback+e.Lessons) == "" {
			continue
		}
		title := e.EventTitle
		if title == "" {
			title = "Interview"
		}
		when := e.EventAt
		if len(when) >= 10 {
			when = when[:10]
		}
		fmt.Fprintf(&b, "\n### %s, %s — %s\n", title, when, e.Outcome)
		if t := strings.TrimSpace(e.Feedback); t != "" {
			b.WriteString("- Feedback: " + oneLine(t) + "\n")
		}
		if t := strings.TrimSpace(e.Lessons); t != "" {
			b.WriteString("- Lesson: " + oneLine(t) + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "## Lessons From Past Interviews" + b.String()
}
