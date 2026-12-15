package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ---------- a change of taste ----------

// Drift is what moved in the last 45 days against the months before.
type Drift struct {
	Rising []string `json:"rising"`
	Fading []string `json:"fading"`
}

// drift needs enough history to mean anything, and only reports traits that moved a lot.
func (m *Model) drift() Drift {
	d := Drift{Rising: []string{}, Fading: []string{}}
	//a change needs history on both sides: enough from before the last 45 days to have a taste to move from,
	//and enough from since to be a real shift, not a handful of saves
	var older, recent float64
	for _, a := range m.Affinities {
		older += math.Abs(a.older)
		recent += math.Abs(a.recent)
	}
	if m.Signals < 12 || older < 10 || recent < 10 {
		return d
	}
	type moved struct {
		label string
		delta float64
	}
	var up, down []moved
	for _, a := range m.Affinities {
		switch {
		case a.recent >= 2 && a.older <= 0.5:
			up = append(up, moved{a.Label, a.recent})
		case a.older >= 3 && a.recent <= 0.5:
			down = append(down, moved{a.Label, a.older})
		}
	}
	top := func(l []moved) []string {
		sort.Slice(l, func(i, j int) bool {
			if l[i].delta != l[j].delta {
				return l[i].delta > l[j].delta
			}
			return l[i].label < l[j].label
		})
		var out []string
		for i, x := range l {
			if i == 4 {
				break
			}
			out = append(out, x.label)
		}
		if out == nil {
			out = []string{}
		}
		return out
	}
	d.Rising, d.Fading = top(up), top(down)
	return d
}

// ---------- what the person keeps passing on ----------

// Pass is a trait the person throws away far more often than not.
type Pass struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Trashed int    `json:"trashed"`
	Total   int    `json:"total"`
}

func passes(jobs []jobRow, prefs []IntelPreference, muted map[string]bool) []Pass {
	type tally struct{ trashed, total int }
	by := map[string]*tally{}
	labels := map[string][2]string{}
	for _, j := range jobs {
		for _, t := range traitsOf(j.Traits) {
			if t.kind != "mode" && t.kind != "place" && t.kind != "skill" {
				continue
			}
			k := affinityKey(t.kind, t.label)
			if by[k] == nil {
				by[k] = &tally{}
				labels[k] = [2]string{t.kind, t.label}
			}
			by[k].total++
			if j.Trashed {
				by[k].trashed++
			}
		}
	}
	stated := map[string]bool{}
	for _, p := range prefs {
		stated[affinityKey(p.Kind, p.Value)] = true
	}
	var out []Pass
	for k, t := range by {
		if t.total < 5 || float64(t.trashed)/float64(t.total) < 0.6 || stated[k] || muted[k] {
			continue
		}
		out = append(out, Pass{Kind: labels[k][0], Label: labels[k][1], Trashed: t.trashed, Total: t.total})
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := float64(out[i].Trashed)/float64(out[i].Total), float64(out[j].Trashed)/float64(out[j].Total)
		if ri != rj {
			return ri > rj
		}
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > 4 {
		out = out[:4]
	}
	if out == nil {
		out = []Pass{}
	}
	return out
}

// ---------- skills over time ----------

// TimelineQuarter lists the skills that began in one quarter.
type TimelineQuarter struct {
	Quarter string   `json:"quarter"` // "2026 Q3"
	Skills  []string `json:"skills"`
}

func quarterOf(day string) string {
	t, ok := parseDay(day)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d Q%d", t.Year(), (int(t.Month())-1)/3+1)
}

func timeline(skills []IntelSkill) []TimelineQuarter {
	by := map[string][]string{}
	for _, s := range skills {
		if s.Status == "want" {
			continue
		}
		day := s.Since
		if day == "" {
			day = s.CreatedAt
		}
		q := quarterOf(day)
		if q == "" {
			continue
		}
		name := s.Name
		if s.AtWork {
			name += " ✓"
		}
		by[q] = append(by[q], name)
	}
	var qs []string
	for q := range by {
		qs = append(qs, q)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(qs)))
	out := []TimelineQuarter{}
	for _, q := range qs {
		sort.Strings(by[q])
		out = append(out, TimelineQuarter{q, by[q]})
	}
	return out
}

// ---------- search health ----------

// SourceHealth is how one source or kind of role has gone.
type SourceHealth struct {
	Name    string  `json:"name"`
	Saved   int     `json:"saved"`
	Applied int     `json:"applied"`
	Replied int     `json:"replied"` // moved past Applied
	Rate    float64 `json:"rate"`    // replied / applied
}

// Health answers which searches and kinds of role are worth the effort.
type Health struct {
	Sources   []SourceHealth `json:"sources"`
	Families  []SourceHealth `json:"families"`
	ReplyDays float64        `json:"reply_days"` // median days from applying to the first answer
	Replies   int            `json:"replies"`    // how many answers that figure rests on
}

var families = []struct{ name, word string }{
	{"Engineering", "engineer"}, {"Engineering", "developer"}, {"Data", "analyst"}, {"Data", "scientist"}, {"Data", "data"},
	{"Product & design", "product"}, {"Product & design", "designer"}, {"Management", "manager"}, {"Management", "director"},
}

func familyOf(title string) string {
	low := strings.ToLower(title)
	for _, f := range families {
		if strings.Contains(low, f.word) {
			return f.name
		}
	}
	return "Other"
}

func healthRows(by map[string]*SourceHealth, limit int) []SourceHealth {
	out := []SourceHealth{}
	for _, h := range by {
		if h.Applied > 0 {
			h.Rate = float64(h.Replied) / float64(h.Applied)
		}
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Applied != out[j].Applied {
			return out[i].Applied > out[j].Applied
		}
		if out[i].Saved != out[j].Saved {
			return out[i].Saved > out[j].Saved
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (in *Intel) health(ctx context.Context, jobs []jobRow) (Health, error) {
	src, fam := map[string]*SourceHealth{}, map[string]*SourceHealth{}
	bump := func(m map[string]*SourceHealth, name string) *SourceHealth {
		if m[name] == nil {
			m[name] = &SourceHealth{Name: name}
		}
		return m[name]
	}
	for _, j := range jobs {
		if j.Trashed {
			continue
		}
		source := j.Source
		if source == "" {
			source = "manual"
		}
		for _, h := range []*SourceHealth{bump(src, source), bump(fam, familyOf(j.Traits.Title))} {
			h.Saved++
			switch j.Status {
			case "Applied":
				h.Applied++
			case "Interviewing", "Offered", "Rejected":
				h.Applied++
				h.Replied++
			}
		}
	}
	out := Health{Sources: healthRows(src, 6), Families: healthRows(fam, 6)}

	// how long an answer takes: from the move to Applied to the first move past it
	rows, err := in.s.db.QueryContext(ctx, `SELECT application_id, detail, created_at FROM application_events
  WHERE kind = 'status' ORDER BY id`)
	if err != nil {
		return out, mapErr(err)
	}
	defer rows.Close()
	applied := map[int64]time.Time{}
	answered := map[int64]bool{}
	var days []float64
	for rows.Next() {
		var id int64
		var detail, at string
		if err := rows.Scan(&id, &detail, &at); err != nil {
			return out, err
		}
		stamp, err := time.Parse("2006-01-02T15:04:05Z", at)
		if err != nil {
			if stamp, err = time.Parse(time.RFC3339, at); err != nil {
				continue
			}
		}
		to := detail
		if i := strings.LastIndex(detail, "→"); i >= 0 {
			to = strings.TrimSpace(detail[i+len("→"):])
		} else {
			to = strings.TrimSpace(strings.TrimPrefix(detail, "moved to "))
		}
		switch to {
		case "Applied":
			if _, ok := applied[id]; !ok {
				applied[id] = stamp
			}
		case "Interviewing", "Offered", "Rejected":
			if t0, ok := applied[id]; ok && !answered[id] {
				answered[id] = true
				days = append(days, stamp.Sub(t0).Hours()/24)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return out, mapErr(err)
	}
	out.Replies = len(days)
	out.ReplyDays = medianF(days)
	return out, nil
}

// ---------- pay over time ----------

// PayPoint is the median pay stated by the postings that arrived in one week.
type PayPoint struct {
	Start  string `json:"start"`
	Median int64  `json:"median"`
	N      int    `json:"n"`
}

func payTrend(jobs []jobRow, weeks []Week) []PayPoint {
	idx := map[string]int{}
	for i, w := range weeks {
		idx[w.Start] = i
	}
	buckets := make([][]int64, len(weeks))
	for _, j := range jobs {
		if j.Trashed {
			continue
		}
		mid := payMid(j.Traits)
		if mid <= 0 {
			continue
		}
		if day, ok := parseDay(j.CreatedAt); ok {
			if i, ok := idx[weekStart(day)]; ok {
				buckets[i] = append(buckets[i], mid)
			}
		}
	}
	out := make([]PayPoint, len(weeks))
	for i, w := range weeks {
		out[i] = PayPoint{Start: w.Start, N: len(buckets[i]), Median: median64(buckets[i])}
	}
	return out
}

// ---------- the week in review ----------

// Digest is what changed in the last seven days.
type Digest struct {
	Since     string `json:"since"`
	NewJobs   int    `json:"new_jobs"`
	NewLikely int    `json:"new_likely"` // new jobs that match what the person likes (score 65+)
	Applied   int    `json:"applied"`    // jobs that reached Applied this week
	Wins      int    `json:"wins"`
	TopTitle  string `json:"top_title"`
	TopCo     string `json:"top_company"`
	TopID     int64  `json:"top_job_id"`
	TopScore  int    `json:"top_score"`
}

func (in *Intel) digest(ctx context.Context, model *Model, jobs []jobRow, wins []IntelWin) Digest {
	cut := time.Now().UTC().AddDate(0, 0, -7)
	d := Digest{Since: cut.Format("2006-01-02")}
	for _, j := range jobs {
		if j.Trashed {
			continue
		}
		day, ok := parseDay(j.CreatedAt)
		if !ok || day.Before(cut) {
			continue
		}
		d.NewJobs++
		score, _ := model.Score(j.Traits)
		if score >= 65 {
			d.NewLikely++
		}
		if score > d.TopScore && (j.Status == "" || j.Status == "Saved") {
			d.TopScore, d.TopTitle, d.TopCo, d.TopID = score, j.Traits.Title, j.Traits.Company, j.ID
		}
	}
	for _, w := range wins {
		if w.OccurredOn >= d.Since {
			d.Wins++
		}
	}
	var n int
	_ = in.s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT application_id) FROM application_events WHERE kind = 'status'
  AND created_at >= ? AND (detail LIKE '%→ Applied' OR detail = 'moved to Applied')`, d.Since).Scan(&n)
	d.Applied = n
	return d
}

// ---------- say why ----------

// Explain says in a sentence why a job rates the way it does, from the traits that moved the score.
// It returns the traits it used too, so a model can put the same facts in its own words.
func (in *Intel) Explain(ctx context.Context, jobID int64) (string, int, []string, error) {
	if err := in.CheckKey(ctx); err != nil {
		return "", 0, nil, err
	}
	jobs, err := in.jobRows(ctx)
	if err != nil {
		return "", 0, nil, err
	}
	model, err := in.Build(ctx)
	if err != nil {
		return "", 0, nil, err
	}
	for _, j := range jobs {
		if j.ID != jobID {
			continue
		}
		score, reasons := model.Score(j.Traits)
		return sentence(j.Traits.Title, score, reasons), score, reasons, nil
	}
	return "", 0, nil, ErrNotFound
}

func sentence(title string, score int, reasons []string) string {
	var plus, minus []string
	for _, r := range reasons {
		switch {
		case strings.HasPrefix(r, "+ "):
			plus = append(plus, strings.TrimPrefix(r, "+ "))
		case strings.HasPrefix(r, "− "):
			minus = append(minus, strings.TrimPrefix(r, "− "))
		}
	}
	switch {
	case len(plus) == 0 && len(minus) == 0:
		return "Nothing Intel has learned pulls this one either way yet."
	case len(minus) == 0:
		return fmt.Sprintf("Rated %d: it has %s, which you keep choosing.", score, join(plus))
	case len(plus) == 0:
		return fmt.Sprintf("Rated %d: it has %s, which you tend to pass on.", score, join(minus))
	}
	return fmt.Sprintf("Rated %d: %s pull you toward it, but %s pull the other way.", score, join(plus), join(minus))
}

func join(l []string) string {
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	case 2:
		return l[0] + " and " + l[1]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// ---------- stories for an interview ----------

// Story is a logged win that bears on a job, to be told in an interview.
type Story struct {
	Win     IntelWin `json:"win"`
	Matches []string `json:"matches"` // what it shares with the job
}

// Stories ranks the logged wins by what they share with a job's skills and title.
func (in *Intel) Stories(ctx context.Context, jobID int64) ([]Story, error) {
	if err := in.CheckKey(ctx); err != nil {
		return nil, err
	}
	jobs, err := in.jobRows(ctx)
	if err != nil {
		return nil, err
	}
	var job *jobRow
	for i := range jobs {
		if jobs[i].ID == jobID {
			job = &jobs[i]
		}
	}
	if job == nil {
		return nil, ErrNotFound
	}
	wins, err := in.Wins(ctx)
	if err != nil {
		return nil, err
	}
	want := map[string]string{}
	for _, s := range job.Traits.Skills {
		want[strings.ToLower(s)] = s
	}
	for w := range titleWords(job.Traits.Title) {
		want[w] = w
	}
	out := []Story{}
	for _, w := range wins {
		hay := strings.ToLower(w.Title + " " + w.Impact + " " + strings.Join(w.Tags, " "))
		var hit []string
		for k, label := range want {
			if strings.Contains(hay, k) {
				hit = append(hit, label)
			}
		}
		if len(hit) > 0 {
			sort.Strings(hit)
			out = append(out, Story{Win: w, Matches: hit})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i].Matches) > len(out[j].Matches) })
	if len(out) > 5 {
		out = out[:5]
	}
	return out, nil
}

// TailorContext is what the on-device writing model may be told about the person: short labels only.
// A locked or empty Intel gives nothing, and the caller carries on without it.
type TailorContext struct {
	Likes, Avoids, Learning, Notes []string
}

func (in *Intel) TailorContext(ctx context.Context) (TailorContext, error) {
	var tc TailorContext
	if err := in.CheckKey(ctx); err != nil {
		return tc, err
	}
	model, err := in.Build(ctx)
	if err != nil {
		return tc, err
	}
	tracked, err := in.Skills(ctx)
	if err != nil {
		return tc, err
	}
	prefs, err := in.Preferences(ctx)
	if err != nil {
		return tc, err
	}
	for _, a := range model.Ranked(true, "skill", "mode", "word") {
		if len(tc.Likes) == 8 {
			break
		}
		tc.Likes = append(tc.Likes, a.Label)
	}
	for _, a := range model.Ranked(false, "skill", "mode") {
		if len(tc.Avoids) == 5 {
			break
		}
		tc.Avoids = append(tc.Avoids, a.Label)
	}
	for _, t := range tracked {
		if t.Status == "learning" || t.Status == "want" {
			tc.Learning = append(tc.Learning, t.Name)
		}
	}
	for _, p := range prefs {
		if p.Note != "" && len(tc.Notes) < 2 {
			tc.Notes = append(tc.Notes, p.Note)
		}
	}
	return tc, nil
}
