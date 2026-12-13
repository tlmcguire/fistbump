package store

import (
	"context"
	"testing"
	"time"
)

func seedListing(t *testing.T, s *Store, url, company, title, location, mode, importedAt string) CatalogListing {
	t.Helper()
	l, err := s.ImportCatalogListing(context.Background(), CatalogListing{
		ListingURL: url, CompanyName: company, PositionTitle: title,
		Location: location, WorkMode: mode, ImportedAt: importedAt,
	})
	if err != nil {
		t.Fatalf("ImportCatalogListing: %v", err)
	}
	return l
}

func TestEnsureListingIndexRebuildsAndPrunes(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	recent := now.Add(-1 * time.Hour).Format(stampLayout)
	old := now.Add(-30 * 24 * time.Hour).Format(stampLayout)

	seedListing(t, s, "https://x/1", "Acme", "Senior Security Engineer", "Austin, TX", "On-site", recent)
	seedListing(t, s, "https://x/2", "Globex", "Barista", "Dallas, TX", "On-site", old)

	rebuilt, err := s.EnsureListingIndex(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !rebuilt {
		t.Error("first sync should rebuild")
	}
	// The recent listing is recallable; the 30-day-old one is pruned by the TTL.
	hits, err := s.ListingIndexSearch(ctx, `"security"`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Title != "Senior Security Engineer" || hits[0].ListingURL != "https://x/1" {
		t.Errorf("hits = %+v, want only the recent security listing", hits)
	}
	if hits[0].WorkMode != "On-site" {
		t.Errorf("work_mode = %q, want On-site carried through", hits[0].WorkMode)
	}

	// Nothing changed: the second sync is a no-op.
	rebuilt, err = s.EnsureListingIndex(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt {
		t.Error("second sync with an unchanged catalog should not rebuild")
	}

	// A new listing makes the index stale again.
	seedListing(t, s, "https://x/3", "Acme", "Security Analyst", "Remote", "Remote", recent)
	rebuilt, err = s.EnsureListingIndex(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	if !rebuilt {
		t.Error("sync after a catalog change should rebuild")
	}
	hits, err = s.ListingIndexSearch(ctx, `"security"`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Errorf("hits = %d, want both security listings after the rebuild", len(hits))
	}
}

func TestListingIndexSearchMatchesCompanyAndOrdersByRank(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	recent := time.Now().UTC().Add(-1 * time.Hour).Format(stampLayout)
	seedListing(t, s, "https://x/1", "Acme", "Security Engineer", "Austin", "On-site", recent)
	seedListing(t, s, "https://x/2", "Acme Holdings", "Analyst", "Austin", "On-site", recent)
	seedListing(t, s, "https://x/3", "Other", "Engineer", "Remote", "Remote", recent)
	if _, err := s.EnsureListingIndex(ctx, 7); err != nil {
		t.Fatal(err)
	}
	// Company match: "acme" is in the company column of both Acme listings.
	hits, err := s.ListingIndexSearch(ctx, `"acme"`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 {
		t.Errorf("company hits = %d, want 2", len(hits))
	}
	// OR across keywords recalls either word.
	hits, err = s.ListingIndexSearch(ctx, `"analyst" OR "engineer"`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) < 3 {
		t.Errorf("OR hits = %d, want at least 3", len(hits))
	}
	for i := 1; i < len(hits); i++ {
		if hits[i].Rank < hits[i-1].Rank {
			t.Errorf("hits not ordered by rank: %+v", hits)
		}
	}
}
