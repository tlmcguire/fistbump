package achievements

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func at(day int, hour int) *time.Time {
	t := time.Date(2026, 3, day, hour, 0, 0, 0, time.UTC)
	return &t
}

func byID(t *testing.T, list []Achievement, id string) Achievement {
	t.Helper()
	for _, a := range list {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no achievement %q", id)
	return Achievement{}
}

func sent(days ...int) []AppFact {
	var out []AppFact
	for _, d := range days {
		out = append(out, AppFact{AppliedAt: at(d, 9)})
	}
	return out
}

func TestNothingEarned(t *testing.T) {
	list := Compute(Facts{})
	if len(list) != len(IDs()) {
		t.Fatalf("got %d achievements, want %d", len(list), len(IDs()))
	}
	for _, a := range list {
		if a.EarnedAt != nil {
			t.Errorf("%s earned with no data: %s", a.ID, *a.EarnedAt)
		}
		if a.Title == "" || a.Description == "" || a.Art == "" {
			t.Errorf("%s is missing text or art: %+v", a.ID, a)
		}
	}
	if p := byID(t, list, "applications_10").Progress; p == nil || p.Current != 0 || p.Target != 10 {
		t.Errorf("applications_10 progress = %+v", p)
	}
	if p := byID(t, list, "first_application").Progress; p != nil {
		t.Errorf("first_application should carry no progress, got %+v", p)
	}
}

func TestOrderIsTheCatalogAndStable(t *testing.T) {
	f := Facts{SearchSaved: at(1, 1), Applications: sent(3, 4, 5)}
	a, b := Compute(f), Compute(f)
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs differ")
	}
	var ids []string
	for _, x := range a {
		ids = append(ids, x.ID)
	}
	if !reflect.DeepEqual(ids, IDs()) {
		t.Errorf("order %v, want catalog order %v", ids, IDs())
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate id %s", id)
		}
		seen[id] = true
	}
}

func TestOneOffRules(t *testing.T) {
	f := Facts{SearchSaved: at(2, 8), TailoredBuilt: at(3, 8), PDFExported: at(4, 8), CoverLetter: at(5, 8), FollowUp: at(6, 8)}
	list := Compute(f)
	for id, want := range map[string]string{
		"first_search": "2026-03-02T08:00:00Z", "first_tailored": "2026-03-03T08:00:00Z", "first_pdf": "2026-03-04T08:00:00Z",
		"first_cover_letter": "2026-03-05T08:00:00Z", "first_follow_up": "2026-03-06T08:00:00Z",
	} {
		got := byID(t, list, id).EarnedAt
		if got == nil || *got != want {
			t.Errorf("%s earned_at = %v, want %s", id, got, want)
		}
	}
}

func TestApplicationCountBoundaries(t *testing.T) {
	nine := make([]int, 9)
	for i := range nine {
		nine[i] = i + 1
	}
	list := Compute(Facts{Applications: sent(nine...)})
	if a := byID(t, list, "applications_10"); a.EarnedAt != nil || a.Progress.Current != 9 || a.Progress.Target != 10 {
		t.Errorf("nine applications: %+v progress %+v", a, a.Progress)
	}
	if a := byID(t, list, "first_application"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-01T09:00:00Z" {
		t.Errorf("first_application = %v", a.EarnedAt)
	}
	ten := append(append([]int{}, nine...), 10)
	list = Compute(Facts{Applications: sent(ten...)})
	if a := byID(t, list, "applications_10"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-10T09:00:00Z" {
		t.Errorf("ten applications: earned_at = %v", a.EarnedAt)
	}
	if a := byID(t, list, "applications_25"); a.EarnedAt != nil || a.Progress.Current != 10 {
		t.Errorf("applications_25 after ten = %+v progress %+v", a, a.Progress)
	}
}

func TestApplicationOrderDoesNotMatter(t *testing.T) {
	// the 10th application is the 10th by date, not by the order the rows arrive in
	days := []int{10, 3, 9, 1, 8, 2, 7, 4, 6, 5, 20}
	list := Compute(Facts{Applications: sent(days...)})
	if a := byID(t, list, "applications_10"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-10T09:00:00Z" {
		t.Errorf("earned_at = %v", a.EarnedAt)
	}
}

func TestBusyWeekBoundary(t *testing.T) {
	// five within exactly seven days (day 1 09:00 to day 8 09:00) counts
	list := Compute(Facts{Applications: sent(1, 2, 3, 4, 8)})
	if a := byID(t, list, "busy_week"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-08T09:00:00Z" {
		t.Errorf("exactly a week: earned_at = %v", a.EarnedAt)
	}
	// one hour over a week does not
	over := Facts{Applications: []AppFact{
		{AppliedAt: at(1, 9)}, {AppliedAt: at(2, 9)}, {AppliedAt: at(3, 9)}, {AppliedAt: at(4, 9)}, {AppliedAt: at(8, 10)},
	}}
	a := byID(t, Compute(over), "busy_week")
	if a.EarnedAt != nil || a.Progress.Current != 4 || a.Progress.Target != 5 {
		t.Errorf("just over a week: %+v progress %+v", a, a.Progress)
	}
	// a later busy week still earns it, at its own fifth
	later := Compute(Facts{Applications: sent(1, 10, 20, 21, 22, 23, 24)})
	if a := byID(t, later, "busy_week"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-24T09:00:00Z" {
		t.Errorf("later week: earned_at = %v", a.EarnedAt)
	}
}

func TestStageRulesTakeTheEarliest(t *testing.T) {
	f := Facts{Applications: []AppFact{
		{AppliedAt: at(1, 9), InterviewAt: at(9, 9)},
		{AppliedAt: at(2, 9), InterviewAt: at(5, 9), OfferAt: at(12, 9)},
		{AppliedAt: at(3, 9), OfferAt: at(11, 9)},
	}}
	list := Compute(f)
	if a := byID(t, list, "first_interview"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-05T09:00:00Z" {
		t.Errorf("first_interview = %v", a.EarnedAt)
	}
	if a := byID(t, list, "first_offer"); a.EarnedAt == nil || *a.EarnedAt != "2026-03-11T09:00:00Z" {
		t.Errorf("first_offer = %v", a.EarnedAt)
	}
}

func TestEveryBadgeHasArt(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "app", "renderer", "views", "graphics", "mascots")
	for _, a := range Compute(Facts{}) {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(a.Art))); err != nil {
			t.Errorf("%s: art %q is not in the mascot folder", a.ID, a.Art)
		}
	}
}
