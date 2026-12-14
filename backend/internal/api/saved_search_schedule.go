package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/connectors"
	"github.com/tlmcguire/fistbump/backend/internal/store"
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
	if connection, ok := r.Context().Value(agentConnectionKey{}).(store.AgentConnection); ok &&
		!connection.Allows(store.AgentScopeFit) && len(schedule.LatestResult) > 0 && string(schedule.LatestResult) != "null" {
		var result connectors.SearchResult
		if err := json.Unmarshal(schedule.LatestResult, &result); err != nil {
			return err
		}
		result.KeywordsUsed, result.ExpandedTitles = nil, nil
		for i := range result.Postings {
			result.Postings[i].Fit = nil
			result.Postings[i].Ratings = nil
			result.Postings[i].SkillScore = 0
			result.Postings[i].Score = 0
		}
		schedule.LatestResult, err = json.Marshal(result)
		if err != nil {
			return err
		}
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

func (s *Server) savedScheduleRun(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	paused, err := s.store.SavedSearchSchedulesPaused(r.Context())
	if err != nil {
		return storeError(err, "Schedule")
	}
	if paused {
		return conflict("Scheduled checks are paused. Resume them in Settings → Desktop and shortcuts.")
	}
	schedule, err := s.store.QueueSavedSearch(r.Context(), id, time.Now())
	if err != nil {
		return storeError(err, "Schedule")
	}
	select {
	case s.scheduleWake <- struct{}{}:
	default:
	}
	writeJSON(w, http.StatusAccepted, schedule)
	return nil
}

func (s *Server) savedScheduleHistory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	runs, err := s.store.SavedSearchRuns(r.Context(), id)
	if err != nil {
		return storeError(err, "Saved search history")
	}
	writeJSON(w, http.StatusOK, runs)
	return nil
}

// RunSavedSearchSchedules runs only in the desktop-owned core. Searches are opt-in and
// run one at a time. Each wake checks at most one due schedule.
func (s *Server) RunSavedSearchSchedules(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	s.runDueSearch(ctx, time.Now())
	s.runLaunchSearches(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.runDueSearch(ctx, time.Now())
		case <-s.scheduleWake:
			s.runDueSearch(ctx, time.Now())
		}
	}
}

// launchSearchCap bounds how many due searches one launch may run, so a
// backlog cannot tie up the scheduler for minutes on end.
const launchSearchCap = 20

// runLaunchSearches runs every due search once when the app starts, when the
// automation.run_on_launch setting is on (item 14; item 18 pairs with it).
// Claiming a search moves its next run forward by its interval, so nothing
// runs twice from one launch.
func (s *Server) runLaunchSearches(ctx context.Context) {
	if !s.runOnLaunchEnabled(ctx) {
		return
	}
	for i := 0; i < launchSearchCap; i++ {
		if !s.runDueSearch(ctx, time.Now()) {
			return
		}
	}
}

func (s *Server) runOnLaunchEnabled(ctx context.Context) bool {
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return false
	}
	on, _ := values["automation.run_on_launch"].(string)
	return on == "on"
}

// runDueSearch leases and runs one due scheduled search, and reports whether
// a search was claimed, so the launch drain knows when nothing is due anymore.
func (s *Server) runDueSearch(ctx context.Context, now time.Time) bool {
	claimed, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		return false
	}
	work, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	result, err := s.scheduledSearch(work, claimed.SearchID)
	failure := ""
	var snapshot json.RawMessage
	if err != nil {
		failure = "Search could not finish. Fistbump will try again at the next scheduled check."
	} else if len(result.Postings) == 0 && (result.RateLimited || len(result.Errors) > 0) {
		failure = "Some sources could not be searched. Showing results from the last completed check."
	} else {
		result.Partial = result.Partial || result.RateLimited || len(result.Errors) > 0
		snapshot, err = json.Marshal(result)
		if err != nil {
			failure = "Could not store the latest search results."
		}
	}
	finishedAt := time.Now()
	if err := s.store.FinishSavedSearchSchedule(ctx, claimed, finishedAt, snapshot, failure); err != nil {
		return true
	}
	s.publishSearchRun(ctx, claimed.SearchID, finishedAt, result, failure)
	return true
}

// runStampLayout matches the schema's timestamp format, to the second, in UTC.
const runStampLayout = "2006-01-02T15:04:05Z"

// publishSearchRun tells every open stream what a finished run found (item 14).
// A successful run reports its new and changed counts; a failed run reports the
// error with zero counts. The renderer uses this to refresh badges by push and
// (item 15) to raise a notification.
func (s *Server) publishSearchRun(ctx context.Context, id int64, at time.Time, result connectors.SearchResult, failure string) {
	name := ""
	if search, err := s.store.GetSavedSearch(ctx, id); err == nil {
		name = search.Name
	}
	payload := map[string]any{
		"id":            id,
		"name":          name,
		"new_count":     0,
		"changed_count": 0,
		"partial":       false,
		"error":         failure,
		"at":            at.UTC().Format(runStampLayout),
	}
	if failure == "" {
		payload["new_count"] = result.NewSinceLastCheck
		payload["changed_count"] = result.ChangedSinceLastCheck
		payload["partial"] = result.Partial
	}
	s.events.Publish("saved-search-run", payload)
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
	ids := make([]string, 0, len(result.Postings))
	for i := range result.Postings {
		p := &result.Postings[i]
		if p.Identity == "" {
			p.Identity = postingIdentity(*p)
		}
		ids = append(ids, p.Identity)
	}
	known, err := s.store.SearchObservedFacts(ctx, id, ids)
	if err != nil {
		return connectors.SearchResult{}, err
	}
	// Older schedules have one snapshot but no observation history until their
	// next check. Use those posting facts as the initial comparison.
	for _, posting := range previous.Postings {
		if _, found := known[posting.Identity]; !found {
			known[posting.Identity] = store.SearchPostingFacts(posting)
		}
	}
	snapshot := make(map[string]bool)
	changed := make(map[string]bool)
	for i := range result.Postings {
		p := &result.Postings[i]
		// Retain links and search facts. Opening the result loads the private catalog or source record.
		p.RawText = ""
		if old, found := known[p.Identity]; found {
			if old != store.SearchPostingFacts(*p) {
				changed[p.Identity] = true
				p.ScheduleChange = "updated"
			}
			continue
		}
		if hasSnapshot || !baseline["discovery/"+p.Identity] &&
			!baseline[p.Source+"/"+p.Board+"/"+p.ExternalID] && !baseline[p.Board+"/"+p.ExternalID] &&
			!baseline["community/"+p.ExternalID] {
			snapshot[p.Identity] = true
			p.ScheduleChange = "new"
		}
	}
	result.NewSinceLastCheck, result.ChangedSinceLastCheck = len(snapshot), len(changed)
	return result, nil
}
