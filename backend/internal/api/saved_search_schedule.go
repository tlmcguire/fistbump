package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
)

func (s *Server) savedScheduleList(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.store.SavedSearchSchedules(r.Context())
	if err != nil {
		return storeError(err, "Schedule")
	}
	writeJSON(w, http.StatusOK, rows)
	return nil
}

func (s *Server) savedScheduleGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	schedule, err := s.store.SavedSearchSchedule(r.Context(), id)
	if err != nil {
		return storeError(err, "Schedule")
	}
	writeJSON(w, http.StatusOK, schedule)
	return nil
}

func (s *Server) savedSchedulePut(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		IntervalHours int `json:"interval_hours"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	search, err := s.store.GetSavedSearch(ctx, id)
	if err != nil {
		return storeError(err, "Saved search")
	}
	switch body.IntervalHours {
	case 0:
		if err := s.store.DisableSavedSearchSchedule(ctx, id); err != nil {
			return storeError(err, "Schedule")
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	case 6, 12, 24, 168:
	default:
		return validationError("interval_hours", "Choose 6, 12, 24 or 168 hours, or 0 to turn the schedule off.")
	}
	if _, err := savedConnectorQuery(search.QueryJSON, 20, 0); err != nil {
		return err
	}
	out, err := s.store.SetSavedSearchSchedule(ctx, id, body.IntervalHours, time.Now())
	if err != nil {
		return storeError(err, "Schedule")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// RunSavedSearchSchedules runs only in the desktop-owned core. Searches are opt-in and
// run one at a time. Each wake checks at most one due schedule.
func (s *Server) RunSavedSearchSchedules(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.runDueSearch(ctx, now)
		}
	}
}

func (s *Server) runDueSearch(ctx context.Context, now time.Time) {
	claimed, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		return
	}
	work, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	result, err := s.scheduledSearch(work, claimed.SearchID)
	failure := ""
	var snapshot json.RawMessage
	if err != nil {
		failure = "Search could not finish. Fistbump will try again at the next scheduled check."
	} else {
		snapshot, err = json.Marshal(result)
		if err != nil {
			failure = "Could not store the latest search results."
		}
	}
	_ = s.store.FinishSavedSearchSchedule(ctx, claimed, now, snapshot, failure)
}

func (s *Server) scheduledSearch(ctx context.Context, id int64) (connectors.SearchResult, error) {
	search, err := s.store.GetSavedSearch(ctx, id)
	if err != nil {
		return connectors.SearchResult{}, err
	}
	q, err := savedConnectorQuery(search.QueryJSON, 20, 0)
	if err != nil {
		return connectors.SearchResult{}, err
	}
	result, err := s.runSearch(ctx, q)
	if err != nil || ctx.Err() != nil {
		if err == nil {
			err = ctx.Err()
		}
		return connectors.SearchResult{}, err
	}
	baseline := make(map[string]bool, len(search.SeenKeys))
	for _, key := range search.SeenKeys {
		baseline[key] = true
	}
	var previous connectors.SearchResult
	last, lookupErr := s.store.SavedSearchSchedule(ctx, id)
	hasSnapshot := lookupErr == nil && string(last.LatestResult) != "null" && json.Unmarshal(last.LatestResult, &previous) == nil
	previousByID := make(map[string]connectors.Posting, len(previous.Postings))
	for _, posting := range previous.Postings {
		previousByID[posting.Identity] = posting
	}
	snapshot := make(map[string]bool)
	changed := make(map[string]bool)
	for i := range result.Postings {
		p := &result.Postings[i]
		if p.Identity == "" {
			p.Identity = postingIdentity(*p)
		}
		// Retain links and search facts. Opening the result loads the private catalog or source record.
		p.RawText = ""
		if old, found := previousByID[p.Identity]; found {
			if old.PositionTitle != p.PositionTitle || old.CompanyName != p.CompanyName || old.Location != p.Location ||
				old.WorkMode != p.WorkMode || old.EmploymentType != p.EmploymentType || old.PayMin != p.PayMin ||
				old.PayMax != p.PayMax || old.Clearance != p.Clearance || old.CloseDate != p.CloseDate {
				changed[p.Identity] = true
			}
			continue
		}
		if hasSnapshot || !baseline["discovery/"+p.Identity] &&
			!baseline[p.Source+"/"+p.Board+"/"+p.ExternalID] && !baseline[p.Board+"/"+p.ExternalID] &&
			!baseline["community/"+p.ExternalID] {
			snapshot[p.Identity] = true
		}
	}
	result.NewSinceLastCheck, result.ChangedSinceLastCheck = len(snapshot), len(changed)
	return result, nil
}
