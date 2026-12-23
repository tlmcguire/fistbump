package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

// Item 68: posting lifecycle signals are worked out from sightings alone.

func lifecycleOf(t *testing.T, st *Store, key string, now time.Time) models.PostingLifecycle {
	t.Helper()
	got, err := st.PostingLifecycles(context.Background(), []string{key}, now)
	if err != nil {
		t.Fatal(err)
	}
	return got[key]
}

func TestPostingLifecycleLongLiveAndChange(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	day0 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	key := "greenhouse/acme/1"
	role := RoleKey("Acme", "Data Engineer", "Remote")

	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: key, RoleKey: role, ContentHash: "a"}}, day0); err != nil {
		t.Fatal(err)
	}
	// A fresh posting has no signal at all.
	if got, _ := st.PostingLifecycles(ctx, []string{key}, day0); len(got) != 0 {
		t.Fatalf("fresh posting has signals: %+v", got)
	}
	// Seen every 10 days with the same requirements, it goes long-live at 90 days.
	for d := 10; d <= 90; d += 10 {
		if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: key, RoleKey: role, ContentHash: "a"}}, day0.AddDate(0, 0, d)); err != nil {
			t.Fatal(err)
		}
	}
	life := lifecycleOf(t, st, key, day0.AddDate(0, 0, 90))
	if !slices.Equal(life.Signals, []string{models.SignalLongLive}) || life.LiveDays != 90 {
		t.Fatalf("long-live: %+v", life)
	}
	// A sighting without text does not look like a change.
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: key, RoleKey: role}}, day0.AddDate(0, 0, 91)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, key, day0.AddDate(0, 0, 91)); slices.Contains(life.Signals, models.SignalRequirementsChanged) {
		t.Fatalf("textless sighting changed requirements: %+v", life)
	}
	// New requirements are a change, for 30 days.
	changed := day0.AddDate(0, 0, 92)
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: key, RoleKey: role, ContentHash: "b"}}, changed); err != nil {
		t.Fatal(err)
	}
	life = lifecycleOf(t, st, key, changed)
	if !slices.Equal(life.Signals, []string{models.SignalLongLive, models.SignalRequirementsChanged}) ||
		life.RequirementsChangedAt != changed.Format(stampLayout) {
		t.Fatalf("changed: %+v", life)
	}
	if life := lifecycleOf(t, st, key, changed.AddDate(0, 0, 31)); slices.Contains(life.Signals, models.SignalRequirementsChanged) {
		t.Fatalf("change outlived its window: %+v", life)
	}
	// An older sighting arriving late changes nothing.
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: key, RoleKey: role, ContentHash: "z"}}, day0.AddDate(0, 0, 50)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, key, changed); life.LastSeenAt != changed.Format(stampLayout) || life.RequirementsChangedAt != changed.Format(stampLayout) {
		t.Fatalf("late sighting rewrote history: %+v", life)
	}
}

func TestPostingLifecycleVanishAndRepost(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	day0 := time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)
	key := "lever/acme/x1"
	role := RoleKey("Acme", "Platform Engineer", "Berlin")
	sight := func(k string, at time.Time) {
		t.Helper()
		if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: k, RoleKey: role}}, at); err != nil {
			t.Fatal(err)
		}
	}
	sight(key, day0)

	// A key some search saw after the check began stays listed.
	if err := st.MarkPostingsVanished(ctx, []string{key}, day0, day0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, key, day0); len(life.Signals) != 0 {
		t.Fatalf("seen-since key vanished: %+v", life)
	}
	gone := day0.AddDate(0, 0, 2)
	if err := st.MarkPostingsVanished(ctx, []string{key}, gone, gone); err != nil {
		t.Fatal(err)
	}
	life := lifecycleOf(t, st, key, gone)
	if !slices.Equal(life.Signals, []string{models.SignalVanished}) || life.VanishedAt != gone.Format(stampLayout) {
		t.Fatalf("vanished: %+v", life)
	}

	// Seen again, it is reposted and no longer vanished.
	back := day0.AddDate(0, 0, 5)
	sight(key, back)
	life = lifecycleOf(t, st, key, back)
	if !slices.Equal(life.Signals, []string{models.SignalReposted}) || life.RepostCount != 1 || life.VanishedAt != "" {
		t.Fatalf("reposted: %+v", life)
	}

	// A short gap between sightings is not a repost; a long one is.
	other := "lever/acme/x2"
	otherRole := RoleKey("Acme", "Site Reliability Engineer", "Berlin")
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: other, RoleKey: otherRole}}, day0); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: other, RoleKey: otherRole}}, day0.AddDate(0, 0, 14)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, other, day0.AddDate(0, 0, 14)); len(life.Signals) != 0 {
		t.Fatalf("short gap reposted: %+v", life)
	}
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: other, RoleKey: otherRole}}, day0.AddDate(0, 0, 40)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, other, day0.AddDate(0, 0, 40)); !slices.Contains(life.Signals, models.SignalReposted) {
		t.Fatalf("long gap not reposted: %+v", life)
	}
}

func TestPostingLifecycleRepostUnderNewID(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	day0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	role := RoleKey("Acme", "Data  Engineer", "Remote")
	if RoleKey(" ACME ", "data engineer", "remote") != role {
		t.Fatal("role key is not normalized")
	}
	if RoleKey("", "Data Engineer", "Remote") != "" {
		t.Fatal("role key without a company")
	}
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: "greenhouse/acme/1", RoleKey: role}}, day0); err != nil {
		t.Fatal(err)
	}
	// A second requisition of the same role while the first is live is not a repost.
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: "greenhouse/acme/2", RoleKey: role}}, day0.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, "greenhouse/acme/2", day0.AddDate(0, 0, 1)); len(life.Signals) != 0 {
		t.Fatalf("parallel requisition reposted: %+v", life)
	}
	// Both vanish; the role turns up under a third ID and inherits the first sighting.
	if err := st.MarkPostingsVanished(ctx, []string{"greenhouse/acme/1", "greenhouse/acme/2"}, day0.AddDate(0, 0, 10), day0.AddDate(0, 0, 10)); err != nil {
		t.Fatal(err)
	}
	again := day0.AddDate(0, 0, 100)
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: "greenhouse/acme/3", RoleKey: role}}, again); err != nil {
		t.Fatal(err)
	}
	life := lifecycleOf(t, st, "greenhouse/acme/3", again)
	if !slices.Equal(life.Signals, []string{models.SignalReposted, models.SignalLongLive}) ||
		life.FirstSeenAt != day0.Format(stampLayout) || life.LiveDays != 100 || life.RepostCount != 1 {
		t.Fatalf("repost under new ID: %+v", life)
	}
}

func TestPurgeOldPostingLifecycle(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: "a/b/old"}}, old); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPostingSightings(ctx, []PostingSighting{{Key: "a/b/new"}}, recent); err != nil {
		t.Fatal(err)
	}
	n, err := st.PurgeOldPostingLifecycle(ctx, recent.AddDate(-1, 0, 0))
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
}

// The migration seeds the table from item 24's sightings, so an old posting is not new. The
// statement below is the one in 042_posting_lifecycle.sql, run against this schema.
func TestPostingLifecycleSeededFromSearchSeen(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	search, err := st.CreateSavedSearch(ctx, "Alpha", `{"keywords":["go"]}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := st.RecordSearchSeen(ctx, search.ID, []string{"greenhouse/acme/9"}, first); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordSearchSeen(ctx, search.ID, []string{"greenhouse/acme/9"}, first.AddDate(0, 0, 95)); err != nil {
		t.Fatal(err)
	}
	body := `INSERT INTO posting_lifecycle (posting_key, first_seen_at, last_seen_at)
		SELECT posting_key, MIN(first_seen_at), MAX(last_seen_at) FROM search_seen GROUP BY posting_key`
	if _, err := st.db.ExecContext(ctx, body); err != nil {
		t.Fatal(err)
	}
	if life := lifecycleOf(t, st, "greenhouse/acme/9", first.AddDate(0, 0, 95)); life.LiveDays != 95 {
		t.Fatalf("seeded: %+v", life)
	}
}
