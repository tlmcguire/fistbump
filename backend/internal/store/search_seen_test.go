package store

import (
	"context"
	"testing"
	"time"
)

// Item 24: search_seen records which saved searches saw which posting keys, keeps the
// first sighting, and cleans up with the search.
func TestSearchSeenRecordAndInfo(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	first := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	second := time.Date(2026, 3, 9, 10, 0, 0, 0, time.UTC)

	a, err := st.CreateSavedSearch(ctx, "Alpha", `{"keywords":["go"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateSavedSearch(ctx, "Beta", `{"keywords":["go"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := st.RecordSearchSeen(ctx, a.ID, []string{"greenhouse/acme/1", "greenhouse/acme/2"}, first); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSearchSeen(ctx, b.ID, []string{"greenhouse/acme/1", "greenhouse/acme/3"}, second); err != nil {
		t.Fatal(err)
	}
	// A repeat sighting moves last_seen_at and keeps first_seen_at.
	if err := st.RecordSearchSeen(ctx, a.ID, []string{"greenhouse/acme/1"}, second); err != nil {
		t.Fatal(err)
	}

	var firstSeen, lastSeen string
	if err := st.db.QueryRowContext(ctx,
		`SELECT first_seen_at, last_seen_at FROM search_seen WHERE search_id = ? AND posting_key = ?`,
		a.ID, "greenhouse/acme/1").Scan(&firstSeen, &lastSeen); err != nil {
		t.Fatal(err)
	}
	if firstSeen != first.UTC().Format(stampLayout) || lastSeen != second.UTC().Format(stampLayout) {
		t.Fatalf("sightings: first=%s last=%s", firstSeen, lastSeen)
	}

	// All sightings, both searches.
	all, err := st.SearchSeenInfo(ctx, []string{"greenhouse/acme/1", "greenhouse/acme/3"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if all["greenhouse/acme/1"].Count != 2 || len(all["greenhouse/acme/1"].Names) != 2 {
		t.Fatalf("shared key: %+v", all["greenhouse/acme/1"])
	}
	if all["greenhouse/acme/1"].FirstSeenAt != first.UTC().Format(stampLayout) {
		t.Fatalf("first sighting lost: %+v", all["greenhouse/acme/1"])
	}
	if all["greenhouse/acme/3"].Count != 1 || all["greenhouse/acme/3"].Names[0] != "Beta" {
		t.Fatalf("unshared key: %+v", all["greenhouse/acme/3"])
	}

	// The view for Alpha counts only the other searches.
	other, err := st.SearchSeenInfo(ctx, []string{"greenhouse/acme/1"}, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if other["greenhouse/acme/1"].Count != 1 || other["greenhouse/acme/1"].Names[0] != "Beta" {
		t.Fatalf("exclusion failed: %+v", other["greenhouse/acme/1"])
	}
}

// Deleting a saved search removes its sightings; the cleanup sweep finds nothing left over.
func TestSearchSeenCleanup(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	a, err := st.CreateSavedSearch(ctx, "Alpha", `{"keywords":["go"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSearchSeen(ctx, a.ID, []string{"greenhouse/acme/1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, err := st.SearchSeenCount(ctx, a.ID); err != nil || n != 1 {
		t.Fatalf("rows before delete: %d %v", n, err)
	}
	if err := st.DeleteSavedSearch(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := st.SearchSeenCount(ctx, a.ID); err != nil || n != 0 {
		t.Fatalf("rows after delete: %d %v", n, err)
	}
	removed, err := st.PurgeOrphanSearchSeen(ctx)
	if err != nil || removed != 0 {
		t.Fatalf("orphan sweep: %d %v", removed, err)
	}
}

// The acceptance criterion asks for no measurable slowdown on a large table: ten thousand
// sightings across many searches, answered by one indexed grouped query.
func TestSearchSeenScales(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	var ids []int64
	for i := 0; i < 20; i++ {
		search, err := st.CreateSavedSearch(ctx, "Search "+string(rune('A'+i)), `{"keywords":["go"]}`, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, search.ID)
	}
	keys := make([]string, 0, 500)
	for i := 0; i < 500; i++ {
		keys = append(keys, "greenhouse/acme/"+string(rune(i)))
	}
	// 20 searches x 500 keys = 10,000 rows.
	for _, id := range ids {
		if err := st.RecordSearchSeen(ctx, id, keys, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := st.SearchSeenCount(ctx, ids[0]); err != nil || n != 500 {
		t.Fatalf("rows: %d %v", n, err)
	}
	start := time.Now()
	info, err := st.SearchSeenInfo(ctx, keys, ids[0])
	elapsed := time.Since(start)
	if err != nil || len(info) != 500 || info[keys[0]].Count != 19 {
		t.Fatalf("lookup: %d %v", len(info), err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("10k-row lookup took %s", elapsed)
	}
	t.Logf("10k-row lookup: %s", elapsed)
}
