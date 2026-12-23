// Package achievements holds the catalog of milestones Fistbump marks for a person and the rules that decide
// when each was earned. Everything is computed from data that already exists (saved searches, tailored
// resumes, applications and their activity log), so the list is deterministic, never stored, and cannot
// disagree with itself: the gallery and the toasts both read it from here.
package achievements

import (
	"sort"
	"time"
)

// Stamp is the timestamp layout of earned_at: RFC 3339 in UTC, to the second (the schema's own layout).
const Stamp = "2006-01-02T15:04:05Z"

// Week is the window the "five in a week" milestone looks at.
const Week = 7 * 24 * time.Hour

// Facts is everything the rules read: the earliest time each one-off thing happened (nil if it has not),
// and the moments each application reached a stage.
type Facts struct {
	SearchSaved   *time.Time
	TailoredBuilt *time.Time
	PDFExported   *time.Time
	CoverLetter   *time.Time
	FollowUp      *time.Time
	Applications  []AppFact
}

// AppFact is one application's journey: when it was sent, reached an interview, and received an offer.
type AppFact struct {
	AppliedAt   *time.Time
	InterviewAt *time.Time
	OfferAt     *time.Time
}

// Progress says how far a locked achievement is: Current of Target, counted in Unit.
type Progress struct {
	Current int    `json:"current"`
	Target  int    `json:"target"`
	Unit    string `json:"unit"` // "applications" or "applications_week"
}

// Achievement is one badge as the API returns it.
type Achievement struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Art         string    `json:"art"` // a path under views/graphics/mascots
	EarnedAt    *string   `json:"earned_at"`
	Progress    *Progress `json:"progress,omitempty"`
}

type def struct {
	id, title, description, art string
	rule                        func(Facts) (*time.Time, *Progress)
}

// catalog is the one list, in the order the gallery shows it: the path of a first job search, then the
// application milestones, then what comes back.
var catalog = []def{
	{"first_search", "A search to come back to", "Save a search so it can keep watching for you.", "05-searching-wide.png",
		single(func(f Facts) *time.Time { return f.SearchSaved })},
	{"first_tailored", "Tailored", "Build a tailored resume for a job.", "17-tailoring-in-progress.png",
		single(func(f Facts) *time.Time { return f.TailoredBuilt })},
	{"first_cover_letter", "In your own words", "Write a cover letter draft for a job.", "14-writing.png",
		single(func(f Facts) *time.Time { return f.CoverLetter })},
	{"first_pdf", "Ready to send", "Export a resume as a PDF for an application.", "28-cleaning-up.png",
		single(func(f Facts) *time.Time { return f.PDFExported })},
	{"first_application", "Application sent", "Mark an application as Applied.", "20-pdf-exported.png",
		nth(1)},
	{"applications_10", "Ten applications", "Send ten applications.", "fun-screen/05-pixel-heart.png",
		nth(10)},
	{"applications_25", "Twenty-five applications", "Send twenty-five applications.", "fun-screen/04-pixel-cat.png",
		nth(25)},
	{"busy_week", "A busy week", "Send five applications within one week.", "fun-screen/03-tiny-bird-game.png",
		busyWeek},
	{"first_follow_up", "Following up", "Write a follow-up message for an application.", "fun-screen/01-pixel-alien.png",
		single(func(f Facts) *time.Time { return f.FollowUp })},
	{"first_interview", "An interview", "Move an application to Interviewing.", "home/03-youve-got-this.png",
		stage(func(a AppFact) *time.Time { return a.InterviewAt })},
	{"first_offer", "An offer", "Move an application to Offered.", "fun-screen/06-achievement.png",
		stage(func(a AppFact) *time.Time { return a.OfferAt })},
}

func single(get func(Facts) *time.Time) func(Facts) (*time.Time, *Progress) {
	return func(f Facts) (*time.Time, *Progress) { return get(f), nil }
}

func stage(get func(AppFact) *time.Time) func(Facts) (*time.Time, *Progress) {
	return func(f Facts) (*time.Time, *Progress) {
		var first *time.Time
		for _, a := range f.Applications {
			if t := get(a); t != nil && (first == nil || t.Before(*first)) {
				first = t
			}
		}
		return first, nil
	}
}

// appliedTimes is every application's sent time, oldest first.
func appliedTimes(f Facts) []time.Time {
	var out []time.Time
	for _, a := range f.Applications {
		if a.AppliedAt != nil {
			out = append(out, *a.AppliedAt)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// nth is earned when n applications have been sent, at the moment the nth was.
func nth(n int) func(Facts) (*time.Time, *Progress) {
	return func(f Facts) (*time.Time, *Progress) {
		times := appliedTimes(f)
		if len(times) >= n {
			t := times[n-1]
			return &t, &Progress{Current: n, Target: n, Unit: "applications"}
		}
		if n == 1 {
			return nil, nil
		}
		return nil, &Progress{Current: len(times), Target: n, Unit: "applications"}
	}
}

// busyWeek is earned by five applications sent within seven days of each other, at the moment the fifth was.
// Progress is the most sent in any one week so far.
func busyWeek(f Facts) (*time.Time, *Progress) {
	const target = 5
	times := appliedTimes(f)
	best := 0
	var earned *time.Time
	lo := 0
	for hi := range times {
		for times[hi].Sub(times[lo]) > Week {
			lo++
		}
		if n := hi - lo + 1; n > best {
			best = n
		}
		if earned == nil && hi-lo+1 >= target {
			t := times[hi]
			earned = &t
		}
	}
	if best > target {
		best = target
	}
	return earned, &Progress{Current: best, Target: target, Unit: "applications_week"}
}

// Compute evaluates the catalog against the facts, in catalog order.
func Compute(f Facts) []Achievement {
	out := make([]Achievement, 0, len(catalog))
	for _, d := range catalog {
		at, progress := d.rule(f)
		a := Achievement{ID: d.id, Title: d.title, Description: d.description, Art: d.art, Progress: progress}
		if at != nil {
			s := at.UTC().Format(Stamp)
			a.EarnedAt = &s
		}
		out = append(out, a)
	}
	return out
}

// IDs lists the catalog's ids in order.
func IDs() []string {
	out := make([]string, 0, len(catalog))
	for _, d := range catalog {
		out = append(out, d.id)
	}
	return out
}
