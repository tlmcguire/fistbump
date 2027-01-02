package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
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
	// Item 24: the saved-search view counts sightings from the other searches only.
	if len(schedule.LatestResult) > 0 && string(schedule.LatestResult) != "null" {
		var result connectors.SearchResult
		if err := json.Unmarshal(schedule.LatestResult, &result); err == nil {
			s.enrichSeen(r.Context(), result.Postings, id)
			s.enrichLifecycle(r.Context(), result.Postings)
			if schedule.LatestResult, err = json.Marshal(result); err != nil {
				return err
			}
		}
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
	s.maybeAutoDigest(ctx, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.runDueSearch(ctx, time.Now())
			s.maybeAutoDigest(ctx, time.Now())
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
	s.endVacation(ctx)
	claimed, err := s.store.ClaimSavedSearch(ctx, now)
	if err != nil {
		return false
	}
	work, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	result, savedCount, err := s.scheduledSearch(work, claimed.SearchID)
	failure := ""
	offline := false
	var snapshot json.RawMessage
	if err != nil {
		failure = "Search could not finish. Fistbump will try again at the next scheduled check."
	} else if result.Offline {
		// Saved listings are not a check: keep the last completed one rather than overwrite it with old data.
		// Round 5: the check is queued, not dropped — it retries at a short interval so it runs as soon
		// as connectivity returns, and the badge says it is waiting.
		failure = "You appear to be offline. Your check is queued and will run when Fistbump can reach the boards."
		offline = true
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
	if err := s.store.FinishSavedSearchSchedule(ctx, claimed, finishedAt, snapshot, failure, savedCount); err != nil {
		return true
	}
	// Round 5: queue the check when offline, clear the badge when the run succeeded.
	if offline {
		if err := s.store.MarkSavedSearchOfflineQueued(ctx, claimed.SearchID, finishedAt.Add(offlineRequeueAfter)); err != nil {
			slog.Warn("could not queue the offline search", "search_id", claimed.SearchID, "error", err)
		}
	} else if failure == "" {
		if err := s.store.ClearSavedSearchOfflineQueued(ctx, claimed.SearchID); err != nil {
			slog.Warn("could not clear the offline queue badge", "search_id", claimed.SearchID, "error", err)
		}
	}
	s.publishSearchRun(ctx, claimed.SearchID, finishedAt, result, failure)
	return true
}

// offlineRequeueAfter is how soon a check queued while offline retries (round 5).
const offlineRequeueAfter = 10 * time.Minute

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

// scheduledSearch runs one check for a saved search and returns its result plus how
// many postings the search's auto-save rule intake (item 17). The count feeds the
// run row; zero when the search carries no rule or nothing qualified.
func (s *Server) scheduledSearch(ctx context.Context, id int64) (connectors.SearchResult, int, error) {
	search, err := s.store.GetSavedSearch(ctx, id)
	if err != nil {
		return connectors.SearchResult{}, 0, err
	}
	q, err := savedConnectorQuery(search.QueryJSON, 20, 0)
	if err != nil {
		return connectors.SearchResult{}, 0, err
	}
	q.SearchID = id // item 82: this search's own earlier results never count as seen
	started := time.Now()
	result, err := s.runSearch(ctx, q)
	if err != nil || ctx.Err() != nil {
		if err == nil {
			err = ctx.Err()
		}
		return connectors.SearchResult{}, 0, err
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
	// Item 24: record which postings this run saw so other searches can say "seen in
	// N other searches" and this search's "new only" toggle has something to hide.
	// Best-effort: a tracking failure never fails the search itself.
	seenKeys := make([]string, 0, len(result.Postings))
	for i := range result.Postings {
		seenKeys = append(seenKeys, searchSeenKey(result.Postings[i]))
	}
	_ = s.store.RecordSearchSeen(ctx, search.ID, seenKeys, time.Now())
	// Item 68: lifecycle sightings (the raw text is still here for the requirements
	// hash), then what a complete check of the same query no longer returns.
	s.recordLifecycle(ctx, result.Postings, time.Now())
	if hasSnapshot {
		s.markVanished(ctx, previous, result, started, time.Now())
	}
	known, err := s.store.SearchObservedFacts(ctx, id, ids)
	if err != nil {
		return connectors.SearchResult{}, 0, err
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
	// Auto-save intake (item 17) runs before the raw text is dropped, so intake jobs
	// carry the posting's full description.
	savedCount, intake := s.autoSaveNewPostings(ctx, search.ID, result.Postings)
	// Auto-tailor (item 16): when the setting is on, the jobs this run intake queue
	// themselves for tailoring above the fit threshold. It never accepts or exports.
	s.autoTailorIntake(ctx, intake)
	for i := range result.Postings {
		// Retain links and search facts. Opening the result loads the private catalog or source record.
		result.Postings[i].RawText = ""
	}
	result.NewSinceLastCheck, result.ChangedSinceLastCheck = len(snapshot), len(changed)
	return result, savedCount, nil
}

// autoSaveRuleCap bounds how many postings one check may intake, so a bad rule
// cannot flood the database.
const autoSaveRuleCap = 20

// intakeJob is a job a check intake, with the fit it was intake at. The auto-tailor
// hook (item 16) uses it to apply its own threshold to freshly intake jobs.
type intakeJob struct {
	id  int64
	fit int
}

// autoSaveNewPostings intake the new postings a check found that pass the search's
// auto-save rule: fit at or above the threshold, no more than max_missing real gaps.
// Postings without a fit (no resume, or the posting lists no required skills) are
// skipped: there is nothing to gate on. Dedupe is the job store's own connector
// identity, so a posting already saved under any source is never duplicated; only
// rows the save actually created are marked and counted. It returns the count and
// the intake jobs, for the auto-tailor hook to queue.
func (s *Server) autoSaveNewPostings(ctx context.Context, searchID int64, postings []connectors.Posting) (int, []intakeJob) {
	var rule AutoSaveRule
	search, err := s.store.GetSavedSearch(ctx, searchID)
	if err != nil {
		return 0, nil
	}
	if strings.TrimSpace(search.RulesJSON) == "" || search.RulesJSON == "{}" {
		return 0, nil
	}
	if err := json.Unmarshal([]byte(search.RulesJSON), &rule); err != nil || !rule.AutoSave {
		return 0, nil
	}
	saved := 0
	intake := []intakeJob{}
	for i := range postings {
		if saved >= autoSaveRuleCap {
			break
		}
		p := &postings[i]
		if p.ScheduleChange != "new" || p.Fit == nil {
			continue
		}
		if p.Fit.Percent < rule.MinFit || len(p.Fit.Missing) > rule.MaxMissing {
			continue
		}
		out, created, err := s.store.SaveConnectorJob(ctx, s.jobFromPosting(*p), false)
		if err != nil || !created {
			continue
		}
		if err := s.store.MarkJobSavedByRule(ctx, out.ID); err != nil {
			continue
		}
		saved++
		intake = append(intake, intakeJob{id: out.ID, fit: p.Fit.Percent})
	}
	return saved, intake
}

// autoTailorQueueCap bounds how many rounds one check may queue, so a low rule
// threshold cannot flood the tailoring queue.
const autoTailorQueueCap = 10

// autoTailorIntake queues tailoring for the jobs a check intake when the auto-tailor
// setting is on (item 16). Jobs below automation.auto_tailor_min_fit stay for the
// manual queue. Rounds are labeled "auto" and run through the configured engine,
// falling back to rules when no model is ready. Nothing is ever accepted, tracked or
// exported here: every suggestion still waits for a human decision.
func (s *Server) autoTailorIntake(ctx context.Context, intake []intakeJob) int {
	if len(intake) == 0 {
		return 0
	}
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return 0
	}
	if on, _ := values["automation.auto_tailor"].(string); on != "on" {
		return 0
	}
	minFit := 0
	if n, ok := values["automation.auto_tailor_min_fit"].(int); ok {
		minFit = n
	}
	if minFit < 0 {
		minFit = 0
	}
	if minFit > 100 {
		minFit = 100
	}
	engine, _ := values["automation.auto_tailor_engine"].(string)
	var jobIDs []int64
	for _, j := range intake {
		if len(jobIDs) >= autoTailorQueueCap {
			break
		}
		if j.fit >= minFit {
			jobIDs = append(jobIDs, j.id)
		}
	}
	if len(jobIDs) == 0 {
		return 0
	}
	queued, _, err := s.queueRounds(ctx, jobIDs, engine, "auto")
	if err != nil {
		slog.Error("auto-tailor queue failed", "error", err)
		return 0
	}
	return len(queued)
}

// endVacation ends a pause whose resume date has come: the toggle goes off, the missed checks are written to
// search.schedules_away_summary, and the scheduler wakes to catch up. It runs before every claim, so the summary
// is always taken before a resumed check can move a next-run time.
func (s *Server) endVacation(ctx context.Context) {
	ended, err := s.store.EndVacationIfDue(ctx, time.Now())
	if err != nil || !ended {
		return
	}
	select {
	case s.scheduleWake <- struct{}{}:
	default:
	}
}
