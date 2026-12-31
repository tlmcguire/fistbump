package store

import (
	"context"
	"testing"
	"time"
)

// The round-5 offline search queue: a run that finds the app offline is queued for a short
// retry instead of waiting for the full interval, and a successful run clears the badge.
func TestSavedSearchOfflineQueue(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	search, err := s.CreateSavedSearch(ctx, "Go Remote", `{"keywords":["golang"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetSavedSearchSchedule(ctx, search.ID, 24, now); err != nil {
		t.Fatal(err)
	}

	// A scheduled run: the claim moves next_run_at a whole interval forward, and the run
	// finishes offline.
	claimed, err := s.ClaimSavedSearch(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.SearchID != search.ID {
		t.Fatalf("claimed %d, want %d", claimed.SearchID, search.ID)
	}
	if err := s.FinishSavedSearchSchedule(ctx, claimed, now, nil, "You appear to be offline.", 0); err != nil {
		t.Fatal(err)
	}

	// The offline run queues the search: the badge is set and the next check moves up to the
	// retry, sooner than the 24-hour interval the claim left behind.
	retry := now.Add(10 * time.Minute)
	if err := s.MarkSavedSearchOfflineQueued(ctx, search.ID, retry); err != nil {
		t.Fatal(err)
	}
	sched, err := s.SavedSearchSchedule(ctx, search.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sched.OfflineQueuedAt == nil || *sched.OfflineQueuedAt != retry.Format(stampLayout) {
		t.Errorf("badge = %v, want %s", sched.OfflineQueuedAt, retry.Format(stampLayout))
	}
	if want := retry.Format(stampLayout); sched.NextRunAt != want {
		t.Errorf("next_run_at = %s, want %s", sched.NextRunAt, want)
	}

	// Not due before the retry; due at it.
	if _, err := s.ClaimSavedSearch(ctx, now.Add(5*time.Minute)); err == nil {
		t.Error("search claimed before its retry time")
	}
	claimed, err = s.ClaimSavedSearch(ctx, retry.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if claimed.SearchID != search.ID {
		t.Errorf("claimed %d, want %d", claimed.SearchID, search.ID)
	}

	// A successful run clears the badge.
	if err := s.ClearSavedSearchOfflineQueued(ctx, search.ID); err != nil {
		t.Fatal(err)
	}
	sched, err = s.SavedSearchSchedule(ctx, search.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sched.OfflineQueuedAt != nil {
		t.Errorf("badge = %v, want cleared", sched.OfflineQueuedAt)
	}
}
