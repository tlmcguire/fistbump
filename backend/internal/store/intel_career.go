package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// ---------- muted traits ----------

// IntelMute is a learned trait the person told Intel to ignore.
type IntelMute struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	CreatedAt string `json:"created_at"`
}

type muteBody struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// Mutes lists the muted traits, newest first.
func (in *Intel) Mutes(ctx context.Context) ([]IntelMute, error) {
	rows, err := in.s.db.QueryContext(ctx, `SELECT id, created_at, sealed FROM intel_mutes ORDER BY id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []IntelMute{}
	for rows.Next() {
		var m IntelMute
		var sealed []byte
		if err := rows.Scan(&m.ID, &m.CreatedAt, &sealed); err != nil {
			return nil, err
		}
		var b muteBody
		if err := in.open(sealed, &b); err != nil {
			return nil, err
		}
		m.Kind, m.Label = b.Kind, b.Label
		out = append(out, m)
	}
	return out, mapErr(rows.Err())
}

// PutMute makes Intel ignore what it inferred about a trait. What the person states outright is not affected.
func (in *Intel) PutMute(ctx context.Context, kind, label string) (IntelMute, error) {
	label = strings.TrimSpace(label)
	if err := in.CheckKey(ctx); err != nil {
		return IntelMute{}, err
	}
	sealed, err := in.seal(muteBody{Kind: kind, Label: label})
	if err != nil {
		return IntelMute{}, err
	}
	_, err = in.s.db.ExecContext(ctx, `INSERT OR IGNORE INTO intel_mutes (key_hash, created_at, sealed) VALUES (?, ?, ?)`,
		in.c.Lookup("mute", kind, strings.ToLower(label)), now(), sealed)
	if err != nil {
		return IntelMute{}, mapErr(err)
	}
	all, err := in.Mutes(ctx)
	if err != nil {
		return IntelMute{}, err
	}
	for _, m := range all {
		if m.Kind == kind && strings.EqualFold(m.Label, label) {
			return m, nil
		}
	}
	return IntelMute{}, ErrNotFound
}

// DeleteMute lets Intel learn about the trait again.
func (in *Intel) DeleteMute(ctx context.Context, id int64) error {
	return in.deleteByID(ctx, "intel_mutes", id)
}

// ---------- the win log ----------

type winBody struct {
	Title  string   `json:"title"`
	Impact string   `json:"impact,omitempty"`
	Tags   []string `json:"tags,omitempty"`
}

// IntelWin is something the person got done at work.
type IntelWin struct {
	ID         int64    `json:"id"`
	OccurredOn string   `json:"occurred_on"`
	Title      string   `json:"title"`
	Impact     string   `json:"impact"`
	Tags       []string `json:"tags"`
	State      string   `json:"state"`  // new, used or dismissed: what became of its resume bullet
	Bullet     string   `json:"bullet"` // the line it would add to the resume
	CreatedAt  string   `json:"created_at"`
}

// Bullet writes the resume line for a win: the thing, then the result.
func Bullet(title, impact string) string {
	title = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(title), ".;:"))
	impact = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(impact), "."))
	if title == "" {
		return ""
	}
	r := []rune(title)
	r[0] = unicode.ToUpper(r[0])
	line := "- " + string(r)
	if impact != "" {
		line += ": " + impact
	}
	return line
}

// PutWin adds a win, or replaces the one with this id. A blank day means today.
func (in *Intel) PutWin(ctx context.Context, id int64, day, title, impact string, tags []string) (IntelWin, error) {
	title = strings.TrimSpace(title)
	if err := in.CheckKey(ctx); err != nil {
		return IntelWin{}, err
	}
	if _, ok := parseDay(day); !ok {
		day = time.Now().UTC().Format("2006-01-02")
	}
	day = day[:10]
	sealed, err := in.seal(winBody{Title: title, Impact: strings.TrimSpace(impact), Tags: cleanList(tags)})
	if err != nil {
		return IntelWin{}, err
	}
	if id == 0 {
		res, err := in.s.db.ExecContext(ctx, `INSERT INTO intel_wins (occurred_on, created_at, sealed) VALUES (?, ?, ?)`, day, now(), sealed)
		if err != nil {
			return IntelWin{}, mapErr(err)
		}
		id, _ = res.LastInsertId()
	} else {
		res, err := in.s.db.ExecContext(ctx, `UPDATE intel_wins SET occurred_on = ?, sealed = ?, state = 'new' WHERE id = ?`, day, sealed, id)
		if err != nil {
			return IntelWin{}, mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return IntelWin{}, ErrNotFound
		}
	}
	return in.win(ctx, id)
}

func (in *Intel) win(ctx context.Context, id int64) (IntelWin, error) {
	all, err := in.Wins(ctx)
	if err != nil {
		return IntelWin{}, err
	}
	for _, w := range all {
		if w.ID == id {
			return w, nil
		}
	}
	return IntelWin{}, ErrNotFound
}

// Wins lists the logged wins, newest first.
func (in *Intel) Wins(ctx context.Context) ([]IntelWin, error) {
	rows, err := in.s.db.QueryContext(ctx, `SELECT id, occurred_on, state, created_at, sealed FROM intel_wins ORDER BY occurred_on DESC, id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []IntelWin{}
	for rows.Next() {
		var w IntelWin
		var sealed []byte
		if err := rows.Scan(&w.ID, &w.OccurredOn, &w.State, &w.CreatedAt, &sealed); err != nil {
			return nil, err
		}
		var b winBody
		if err := in.open(sealed, &b); err != nil {
			return nil, err
		}
		w.Title, w.Impact, w.Tags = b.Title, b.Impact, b.Tags
		if w.Tags == nil {
			w.Tags = []string{}
		}
		w.Bullet = Bullet(b.Title, b.Impact)
		out = append(out, w)
	}
	return out, mapErr(rows.Err())
}

// DeleteWin removes a win from the log.
func (in *Intel) DeleteWin(ctx context.Context, id int64) error {
	return in.deleteByID(ctx, "intel_wins", id)
}

// DismissWin says the win's bullet is not wanted on the resume.
func (in *Intel) DismissWin(ctx context.Context, id int64) error {
	res, err := in.s.db.ExecContext(ctx, `UPDATE intel_wins SET state = 'dismissed' WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UseWin adds the win's bullet to the end of the description of the current role on the master resume
// and marks it used. ErrConflict means the resume has no current role to add it to.
func (in *Intel) UseWin(ctx context.Context, id int64) (IntelWin, error) {
	w, err := in.win(ctx, id)
	if err != nil {
		return IntelWin{}, err
	}
	if w.State == "used" || w.Bullet == "" {
		return w, nil
	}
	exps, err := in.s.ListExperiences(ctx)
	if err != nil {
		return IntelWin{}, err
	}
	//The current role is the open one at the company the person said they work for; with no match, the open
	//role that started most recently.
	career, err := in.GetCareer(ctx)
	if err != nil {
		return IntelWin{}, err
	}
	pick, latest := -1, ""
	for i, e := range exps {
		if (e.EndDate != nil && strings.TrimSpace(*e.EndDate) != "") || e.DateNA {
			continue
		}
		if career.Company != "" && strings.EqualFold(strings.TrimSpace(e.CompanyName), career.Company) {
			pick = i
			break
		}
		start := ""
		if e.StartDate != nil {
			start = *e.StartDate
		}
		if pick < 0 || start > latest {
			pick, latest = i, start
		}
	}
	if pick < 0 {
		return IntelWin{}, ErrConflict
	}
	e := exps[pick]
	text := ""
	if e.Description != nil {
		text = strings.TrimRight(*e.Description, "\n")
	}
	if text != "" {
		text += "\n"
	}
	text += w.Bullet
	e.Description = &text
	if _, err := in.s.UpdateExperience(ctx, e.ID, e); err != nil {
		return IntelWin{}, err
	}
	if _, err := in.s.db.ExecContext(ctx, `UPDATE intel_wins SET state = 'used' WHERE id = ?`, id); err != nil {
		return IntelWin{}, mapErr(err)
	}
	return in.win(ctx, id)
}

// ---------- the career record ----------

// Career is where the person stands after the search: whether they landed, the pay they earn, and when
// they last had a review. It is kept sealed like the rest of Intel.
type Career struct {
	Landed     bool   `json:"landed"`
	Company    string `json:"company"`
	Title      string `json:"title"`
	Since      string `json:"since"`       // the day they started
	Pay        int64  `json:"pay"`         // yearly, in the same unit as postings state it
	LastReview string `json:"last_review"` // the day of the last review or promotion
	Watch      bool   `json:"watch"`       // keep an eye on the market for better pay
}

// LandSuggestion is the offer the person most likely accepted, to fill the form in.
type LandSuggestion struct {
	JobID   int64  `json:"job_id"`
	Company string `json:"company"`
	Title   string `json:"title"`
	Pay     int64  `json:"pay"`
}

// GetCareer returns the saved career record, or a blank one.
func (in *Intel) GetCareer(ctx context.Context) (Career, error) {
	var c Career
	var sealed []byte
	err := in.s.db.QueryRowContext(ctx, `SELECT sealed FROM intel_meta WHERE key = 'career'`).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, mapErr(err)
	}
	return c, in.open(sealed, &c)
}

// PutCareer saves the career record.
func (in *Intel) PutCareer(ctx context.Context, c Career) (Career, error) {
	if err := in.CheckKey(ctx); err != nil {
		return Career{}, err
	}
	c.Company, c.Title = strings.TrimSpace(c.Company), strings.TrimSpace(c.Title)
	for _, d := range []*string{&c.Since, &c.LastReview} {
		if _, ok := parseDay(*d); ok {
			*d = (*d)[:10]
		} else {
			*d = ""
		}
	}
	if c.Pay < 0 {
		c.Pay = 0
	}
	sealed, err := in.seal(c)
	if err != nil {
		return Career{}, err
	}
	_, err = in.s.db.ExecContext(ctx, `INSERT INTO intel_meta (key, sealed) VALUES ('career', ?)
  ON CONFLICT(key) DO UPDATE SET sealed = excluded.sealed`, sealed)
	return c, mapErr(err)
}

func (in *Intel) suggestLanding(jobs []jobRow) *LandSuggestion {
	var best *jobRow
	for i := range jobs {
		j := &jobs[i]
		if j.Status == "Offered" && !j.Trashed && (best == nil || j.ID > best.ID) {
			best = j
		}
	}
	if best == nil {
		return nil
	}
	return &LandSuggestion{JobID: best.ID, Company: best.Traits.Company, Title: best.Traits.Title, Pay: payMid(best.Traits)}
}

func payMid(t Traits) int64 {
	lo, hi := t.PayMin, t.PayMax
	if lo == 0 {
		lo = hi
	}
	if hi == 0 {
		hi = lo
	}
	return (lo + hi) / 2
}

// ---------- leverage ----------

// LeverageJob is a posting that pays more than the person earns now.
type LeverageJob struct {
	JobID   int64   `json:"job_id"`
	Title   string  `json:"title"`
	Company string  `json:"company"`
	Pay     int64   `json:"pay"`
	Uplift  float64 `json:"uplift"` // 0.12 means 12% more than the person's pay
	Score   int     `json:"score"`
}

// Leverage compares what postings the person would like pay with what they earn.
type Leverage struct {
	Pay          int64         `json:"pay"`
	Postings     int           `json:"postings"`      // matching postings that state a pay
	Above        int           `json:"above"`         // of those, how many pay clearly more
	MedianPay    int64         `json:"median_pay"`    // of the matching postings
	MedianUplift float64       `json:"median_uplift"` // of the ones above
	Fires        bool          `json:"fires"`         // enough evidence to say something
	Top          []LeverageJob `json:"top"`
}

const (
	leverageDays   = 90
	leverageMargin = 1.08 // a posting must pay at least 8% more to count
	leverageFloor  = 0.10 // and the typical one 10% more before Intel says anything
	leverageMinN   = 3    // never from fewer than three postings
)

func titleWords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) >= 3 && !titleStop[w] {
			out[w] = true
		}
	}
	return out
}

func median64(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[len(v)/2]
}

func medianF(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sort.Float64s(v)
	return v[len(v)/2]
}

// leverage looks only at postings that carry a stated pay, that arrived in the last 90 days, that match
// what the person likes, and that fit their role, so one odd posting never reads as a trend.
func (in *Intel) leverage(model *Model, jobs []jobRow, c Career) *Leverage {
	if c.Pay <= 0 {
		return nil
	}
	lv := &Leverage{Pay: c.Pay, Top: []LeverageJob{}}
	mine := titleWords(c.Title)
	cutoff := time.Now().UTC().AddDate(0, 0, -leverageDays)
	var pays []int64
	var ups []float64
	for _, j := range jobs {
		if j.Trashed || j.Archived || (c.Company != "" && strings.EqualFold(j.Traits.Company, c.Company)) {
			continue
		}
		if day, ok := parseDay(j.CreatedAt); !ok || day.Before(cutoff) {
			continue
		}
		mid := payMid(j.Traits)
		//a figure far from the person's own is almost always another unit (hourly, monthly), not a raise
		if mid <= 0 || mid < c.Pay/4 || mid > c.Pay*4 {
			continue
		}
		score, _ := model.Score(j.Traits)
		related := false
		for w := range titleWords(j.Traits.Title) {
			if mine[w] {
				related = true
			}
		}
		if score < 55 || (!related && score < 70) {
			continue
		}
		lv.Postings++
		pays = append(pays, mid)
		if float64(mid) >= float64(c.Pay)*leverageMargin {
			lv.Above++
			up := float64(mid)/float64(c.Pay) - 1
			ups = append(ups, up)
			lv.Top = append(lv.Top, LeverageJob{JobID: j.ID, Title: j.Traits.Title, Company: j.Traits.Company, Pay: mid, Uplift: up, Score: score})
		}
	}
	lv.MedianPay = median64(pays)
	lv.MedianUplift = medianF(ups)
	sort.Slice(lv.Top, func(i, j int) bool { return lv.Top[i].Uplift > lv.Top[j].Uplift })
	if len(lv.Top) > 5 {
		lv.Top = lv.Top[:5]
	}
	lv.Fires = lv.Above >= leverageMinN && lv.MedianUplift >= leverageFloor
	return lv
}

// ---------- the review packet ----------

// Packet writes the one-page summary for a review or promotion: what was done, what was learned, and
// what the market pays, since the given day. It is plain Markdown the person can paste anywhere.
func (in *Intel) Packet(ctx context.Context, since string) (string, error) {
	if err := in.CheckKey(ctx); err != nil {
		return "", err
	}
	career, err := in.GetCareer(ctx)
	if err != nil {
		return "", err
	}
	if _, ok := parseDay(since); !ok {
		since = career.LastReview
	}
	if _, ok := parseDay(since); !ok {
		since = time.Now().UTC().AddDate(-1, 0, 0).Format("2006-01-02")
	}
	since = since[:10]
	wins, err := in.Wins(ctx)
	if err != nil {
		return "", err
	}
	skills, err := in.Skills(ctx)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	name := ""
	if master, err := in.s.GetMaster(ctx); err == nil && master.Profile != nil {
		name = strings.TrimSpace(master.Profile.FullName)
	}
	head := "Review packet"
	if name != "" {
		head += ": " + name
	}
	fmt.Fprintf(&b, "# %s\n\n", head)
	role := strings.TrimSpace(strings.TrimSpace(career.Title) + " " + func() string {
		if career.Company != "" {
			return "at " + career.Company
		}
		return ""
	}())
	if role != "" {
		fmt.Fprintf(&b, "%s\n", role)
	}
	fmt.Fprintf(&b, "Covering %s to %s\n\n", since, time.Now().UTC().Format("2006-01-02"))

	b.WriteString("## What I got done\n\n")
	n := 0
	for _, w := range wins {
		if w.OccurredOn < since {
			continue
		}
		n++
		line := fmt.Sprintf("- **%s** (%s)", w.Title, w.OccurredOn)
		if w.Impact != "" {
			line += ": " + w.Impact
		}
		if len(w.Tags) > 0 {
			line += " [" + strings.Join(w.Tags, ", ") + "]"
		}
		b.WriteString(line + "\n")
	}
	if n == 0 {
		b.WriteString("_Nothing logged in this period._\n")
	}

	b.WriteString("\n## Skills I added\n\n")
	m := 0
	for _, s := range skills {
		day := s.Since
		if day == "" {
			day = s.CreatedAt
		}
		if len(day) < 10 || day[:10] < since || s.Status == "want" {
			continue
		}
		m++
		line := "- " + s.Name
		if s.AtWork {
			line += " (used at work)"
		}
		b.WriteString(line + "\n")
	}
	if m == 0 {
		b.WriteString("_No new skills logged in this period._\n")
	}

	if career.Pay > 0 {
		model, err := in.Build(ctx)
		if err != nil {
			return "", err
		}
		jobs, err := in.jobRows(ctx)
		if err != nil {
			return "", err
		}
		if lv := in.leverage(model, jobs, career); lv != nil && lv.Above > 0 {
			b.WriteString("\n## What the market pays\n\n")
			fmt.Fprintf(&b, "In the last %d days, %d of %d comparable postings that state a salary pay at least 8%% more than my current pay (median %d%% more).\n\n",
				leverageDays, lv.Above, lv.Postings, int(lv.MedianUplift*100+0.5))
			for _, j := range lv.Top {
				fmt.Fprintf(&b, "- %s at %s: %d (%d%% more)\n", j.Title, j.Company, j.Pay, int(j.Uplift*100+0.5))
			}
		}
	}
	return b.String(), nil
}
