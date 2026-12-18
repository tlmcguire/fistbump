package api

// Item 37: response-rate analytics. Pure aggregation over application rows and their activity
// events — one pass, no connectors, no models. Weeks are bucketed by the Monday of date_applied;
// sparse weeks render as zeros, never gaps.

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// weekBucket is one week of the timeline. response_rate is responded/applied (0 when nothing was
// applied that week); rolling_rate averages the response rates of the last four calendar weeks
// that have applications, and is null when there are none.
type weekBucket struct {
	Week         string   `json:"week"`
	Applied      int      `json:"applied"`
	Responded    int      `json:"responded"`
	ResponseRate float64  `json:"response_rate"`
	RollingRate  *float64 `json:"rolling_rate"`
}

// roleBucket is one role keyword group: applications, how many responded, and the rate.
type roleBucket struct {
	Role         string  `json:"role"`
	Applications int     `json:"applications"`
	Responded    int     `json:"responded"`
	ResponseRate float64 `json:"response_rate"`
}

// responseSummary is the average days from date_applied to the first response (Interviewing or
// Offered), over the applications that have a logged transition.
type responseSummary struct {
	AvgDays float64 `json:"avg_days"`
	Count   int     `json:"count"`
}

const dayLayout = "2006-01-02"

// stampLayoutAPI is the schema's timestamp format: UTC, to the second.
const stampLayoutAPI = "2006-01-02T15:04:05Z"

// weekStart returns the Monday 00:00 UTC of the week containing t.
func weekStart(t time.Time) time.Time {
	day := t.UTC()
	wd := (int(day.Weekday()) + 6) % 7 // Monday = 0
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -wd)
}

// stageFromStatusDetail pulls the destination stage out of a status event's detail:
// "Applied → Interviewing" or "moved to Interviewing". Stage names are fixed enum values and none
// is a prefix of another, so the last occurrence is unambiguous.
func stageFromStatusDetail(detail string) string {
	if i := strings.LastIndex(detail, " → "); i >= 0 {
		return strings.TrimSpace(detail[i+len(" → "):])
	}
	if rest, ok := strings.CutPrefix(detail, "moved to "); ok {
		return strings.TrimSpace(rest)
	}
	return ""
}

// reachedInterviewingOrOffered reports whether the application has reached Interviewing or
// Offered: its current status, or a logged move into either stage, so an application rejected
// after an interview still counts as a response.
func reachedInterviewingOrOffered(a models.Application, events []models.ApplicationEvent) bool {
	if a.Status == "Interviewing" || a.Status == "Offered" {
		return true
	}
	for _, ev := range events {
		if ev.Kind != store.AppEventStatus {
			continue
		}
		switch stageFromStatusDetail(ev.Detail) {
		case "Interviewing", "Offered":
			return true
		}
	}
	return false
}

// rolePatterns are deterministic keyword buckets checked in order; the list is documented in
// docs/api.md. Everything else is "other".
var rolePatterns = []struct {
	role string
	re   *regexp.Regexp
}{
	{"engineer", regexp.MustCompile(`(?i)\b(engineer|engineering|developer|programmer|devops|sre|architect)\b|\bdev\b`)},
	{"designer", regexp.MustCompile(`(?i)\b(designer|design|ux|ui)\b`)},
	{"analyst", regexp.MustCompile(`(?i)\b(analyst|analytics)\b`)},
}

func roleOf(title string) string {
	for _, p := range rolePatterns {
		if p.re.MatchString(title) {
			return p.role
		}
	}
	return "other"
}

// buildTimeline buckets applications by the week of their date_applied, oldest week first, up to
// the current week. Applications without a date_applied are not in the timeline. Rates round to
// three decimals.
func buildTimeline(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, now time.Time) []weekBucket {
	buckets := map[string]*weekBucket{}
	minWeek := time.Time{}
	for _, a := range apps {
		if a.DateApplied == nil {
			continue
		}
		day, err := time.Parse(dayLayout, *a.DateApplied)
		if err != nil {
			continue
		}
		monday := weekStart(day)
		key := monday.Format(dayLayout)
		b, ok := buckets[key]
		if !ok {
			b = &weekBucket{Week: key}
			buckets[key] = b
		}
		b.Applied++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
		if minWeek.IsZero() || monday.Before(minWeek) {
			minWeek = monday
		}
	}
	if minWeek.IsZero() {
		return []weekBucket{}
	}
	current := weekStart(now)
	out := []weekBucket{}
	for w := minWeek; !w.After(current); w = w.AddDate(0, 0, 7) {
		b, ok := buckets[w.Format(dayLayout)]
		if !ok {
			b = &weekBucket{Week: w.Format(dayLayout)}
		}
		if b.Applied > 0 {
			b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applied)*1000) / 1000
		}
		out = append(out, *b)
	}
	// Rolling four-week average: for each week, the mean response rate of the last four calendar
	// weeks that have applications.
	for i := range out {
		var sum float64
		n := 0
		for j := i - 3; j <= i; j++ {
			if j >= 0 && out[j].Applied > 0 {
				sum += out[j].ResponseRate
				n++
			}
		}
		if n > 0 {
			r := math.Round(sum/float64(n)*1000) / 1000
			out[i].RollingRate = &r
		}
	}
	return out
}

// buildByRole groups every application by role bucket, most applications first.
func buildByRole(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent) []roleBucket {
	byRole := map[string]*roleBucket{}
	for _, a := range apps {
		role := roleOf(a.PositionTitle)
		b, ok := byRole[role]
		if !ok {
			b = &roleBucket{Role: role}
			byRole[role] = b
		}
		b.Applications++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
	}
	out := []roleBucket{}
	for _, b := range byRole {
		if b.Applications > 0 {
			b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applications)*1000) / 1000
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applications != out[j].Applications {
			return out[i].Applications > out[j].Applications
		}
		return out[i].Role < out[j].Role
	})
	return out
}

// sourceBucket is item 46: one source (Greenhouse, Lever, the web, …), how many applications came
// from it, how many reached a response, and the rate. It is buildByRole over a different
// dimension, so the two reconcile.
type sourceBucket struct {
	Source       string  `json:"source"`
	Applications int     `json:"applications"`
	Responded    int     `json:"responded"`
	ResponseRate float64 `json:"response_rate"`
}

// buildBySource groups every application by the source of the job it came from, most applications
// first. sources maps a job id to its source; a job with no source counts as "unknown" rather than
// being dropped, so the numbers add up to the total. The count is the same as buildByRole, so the
// per-source view never double-counts or disagrees with the per-role one.
func buildBySource(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, sources map[int64]string) []sourceBucket {
	bySource := map[string]*sourceBucket{}
	for _, a := range apps {
		source := strings.TrimSpace(sources[a.JobID])
		if source == "" {
			source = "unknown"
		}
		b, ok := bySource[source]
		if !ok {
			b = &sourceBucket{Source: source}
			bySource[source] = b
		}
		b.Applications++
		if reachedInterviewingOrOffered(a, eventsByApp[a.ID]) {
			b.Responded++
		}
	}
	out := []sourceBucket{}
	for _, b := range bySource {
		if b.Applications > 0 {
			b.ResponseRate = math.Round(float64(b.Responded)/float64(b.Applications)*1000) / 1000
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applications != out[j].Applications {
			return out[i].Applications > out[j].Applications
		}
		return out[i].Source < out[j].Source
	})
	return out
}

// buildTimeToResponse averages the days between date_applied and the first logged move into
// Interviewing or Offered. Applications without a logged transition are left out: without the
// event log there is no honest answer, and guessing from the current status would overstate.
func buildTimeToResponse(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent) responseSummary {
	var total float64
	count := 0
	for _, a := range apps {
		if a.DateApplied == nil {
			continue
		}
		applied, err := time.Parse(dayLayout, *a.DateApplied)
		if err != nil {
			continue
		}
		var first time.Time
		found := false
		for _, ev := range eventsByApp[a.ID] {
			if ev.Kind != store.AppEventStatus {
				continue
			}
			switch stageFromStatusDetail(ev.Detail) {
			case "Interviewing", "Offered":
			default:
				continue
			}
			at, err := time.Parse(stampLayoutAPI, ev.CreatedAt)
			if err != nil {
				continue
			}
			if !found || at.Before(first) {
				first, found = at, true
			}
		}
		if !found {
			continue
		}
		total += first.Sub(applied).Hours() / 24
		count++
	}
	avg := 0.0
	if count > 0 {
		avg = math.Round(total/float64(count)*10) / 10
	}
	return responseSummary{AvgDays: avg, Count: count}
}

// buildTimeInStage averages how long applications spend in each stage. The created event starts
// the clock and each status event moves it; the open interval runs to now. Applications with no
// event log fall back to date_applied (or created_at) and their current stage, per the plan.
func buildTimeInStage(apps []models.Application, eventsByApp map[int64][]models.ApplicationEvent, now time.Time) map[string]float64 {
	type leg struct {
		at    time.Time
		stage string
	}
	sums := map[string]float64{}
	counts := map[string]int{}
	for _, a := range apps {
		var statusLegs []leg
		startStage := a.Status
		start := time.Time{}
		hasLog := false
		for _, ev := range eventsByApp[a.ID] {
			switch ev.Kind {
			case store.AppEventCreated:
				hasLog = true
				if ev.Detail != "" {
					startStage = ev.Detail
				}
				if at, err := time.Parse(stampLayoutAPI, a.CreatedAt); err == nil {
					start = at
				} else {
					start = now
				}
			case store.AppEventStatus:
				stage := stageFromStatusDetail(ev.Detail)
				if stage == "" {
					continue
				}
				if at, err := time.Parse(stampLayoutAPI, ev.CreatedAt); err == nil {
					statusLegs = append(statusLegs, leg{at, stage})
				}
			}
		}
		var legs []leg
		if hasLog {
			legs = append(legs, leg{start, startStage})
			legs = append(legs, statusLegs...)
		} else {
			applied := ""
			if a.DateApplied != nil {
				applied = *a.DateApplied
			}
			if at, err := time.Parse(dayLayout, applied); err == nil {
				start = at
			} else if at, err := time.Parse(stampLayoutAPI, a.CreatedAt); err == nil {
				start = at
			} else {
				start = now
			}
			legs = []leg{{start, a.Status}}
		}
		for i, l := range legs {
			end := now
			if i+1 < len(legs) {
				end = legs[i+1].at
			}
			d := end.Sub(l.at).Hours() / 24
			if d < 0 {
				d = 0
			}
			sums[l.stage] += d
			counts[l.stage]++
		}
	}
	out := map[string]float64{}
	for stage, n := range counts {
		out[stage] = math.Round(sums[stage]/float64(n)*10) / 10
	}
	return out
}
