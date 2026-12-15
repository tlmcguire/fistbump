package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/secure"
)

// Intel is the personal-intelligence store. Everything it writes about the person is sealed with the
// data key first (see the secure package), so the database file holds ids, kinds and times in the
// clear and nothing else.
type Intel struct {
	s *Store
	c *secure.Cipher
}

// NewIntel returns the intelligence store on s, sealing with c.
func NewIntel(s *Store, c *secure.Cipher) *Intel { return &Intel{s: s, c: c} }

// ErrLocked means the data key does not open what is already stored, so nothing is read or written
// until the person resets the intelligence data.
var ErrLocked = errors.New("the intelligence data was sealed with a different key")

// Signal kinds, and how much each one says about interest. Applying says more than saving, and a
// stage reached adds to the stages before it.
var signalWeight = map[string]float64{
	"saved": 1, "applied": 2, "interviewing": 2, "offered": 2, "rejected": 0,
	"trashed": -3, "like": 3, "dislike": -3,
}

// preferenceWeight is what a stated like or dislike counts for. It outweighs any single signal.
const preferenceWeight = 4.0

// Traits is what is remembered about a job when it becomes a signal, so the lesson outlives the job.
type Traits struct {
	Title    string   `json:"title"`
	Company  string   `json:"company"`
	WorkMode string   `json:"work_mode,omitempty"`
	Type     string   `json:"type,omitempty"`
	Location string   `json:"location,omitempty"`
	Skills   []string `json:"skills,omitempty"`
	PayMin   int64    `json:"pay_min,omitempty"`
	PayMax   int64    `json:"pay_max,omitempty"`
}

type signalBody struct {
	JobID  int64   `json:"job_id,omitempty"`
	Traits *Traits `json:"traits,omitempty"`
	Note   string  `json:"note,omitempty"`
}

type skillBody struct {
	Name   string `json:"name"`
	Note   string `json:"note,omitempty"`
	Since  string `json:"since,omitempty"`   // the day the person started on it, YYYY-MM-DD
	AtWork bool   `json:"at_work,omitempty"` // used on the job, not only learned on the side
}

type prefBody struct {
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
}

const sentinel = "fistbump-intelligence-v1"

// CheckKey confirms the data key opens this database, writing the sentinel the first time.
func (in *Intel) CheckKey(ctx context.Context) error {
	var sealed []byte
	err := in.s.db.QueryRowContext(ctx, `SELECT sealed FROM intel_meta WHERE key = 'check'`).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		fresh, sealErr := in.c.Seal([]byte(sentinel))
		if sealErr != nil {
			return sealErr
		}
		_, err = in.s.db.ExecContext(ctx, `INSERT OR IGNORE INTO intel_meta (key, sealed) VALUES ('check', ?)`, fresh)
		return mapErr(err)
	}
	if err != nil {
		return mapErr(err)
	}
	plain, openErr := in.c.Open(sealed)
	if openErr != nil || string(plain) != sentinel {
		return ErrLocked
	}
	return nil
}

func (in *Intel) seal(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return in.c.Seal(raw)
}

func (in *Intel) open(sealed []byte, into any) error {
	raw, err := in.c.Open(sealed)
	if err != nil {
		return ErrLocked
	}
	return json.Unmarshal(raw, into)
}

// ---------- reading what the person has done ----------

type jobRow struct {
	ID        int64
	Traits    Traits
	Trashed   bool
	Archived  bool
	Status    string // the application stage, or "" when the job is not tracked
	CreatedAt string
	Source    string
}

func (in *Intel) jobRows(ctx context.Context) ([]jobRow, error) {
	rows, err := in.s.db.QueryContext(ctx, `SELECT j.id, j.company_name, j.position_title, j.work_mode, j.employment_type,
  j.location, j.pay_min, j.pay_max, j.req_tech_skills, j.pref_tech_skills, j.req_soft_skills, j.pref_soft_skills,
  j.trashed_at IS NOT NULL, j.archived_at IS NOT NULL, COALESCE(a.status, ''), j.created_at, COALESCE(j.connector_source, j.source)
  FROM jobs j LEFT JOIN applications a ON a.job_id = j.id ORDER BY j.id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var out []jobRow
	for rows.Next() {
		var r jobRow
		var mode, typ, loc sql.NullString
		var pmin, pmax sql.NullInt64
		var rt, pt, rs, ps string
		if err := rows.Scan(&r.ID, &r.Traits.Company, &r.Traits.Title, &mode, &typ, &loc, &pmin, &pmax, &rt, &pt, &rs, &ps,
			&r.Trashed, &r.Archived, &r.Status, &r.CreatedAt, &r.Source); err != nil {
			return nil, err
		}
		r.Traits.WorkMode, r.Traits.Type, r.Traits.Location = mode.String, typ.String, loc.String
		r.Traits.PayMin, r.Traits.PayMax = pmin.Int64, pmax.Int64
		r.Traits.Skills = cleanList(append(append(decodeList(rt), decodeList(pt)...), append(decodeList(rs), decodeList(ps)...)...))
		out = append(out, r)
	}
	return out, mapErr(rows.Err())
}

// Sync turns what is in the jobs and applications tables into signals. A signal is written once, so
// running it again only adds what happened since. It is cheap enough to run whenever the page opens.
func (in *Intel) Sync(ctx context.Context) (int, error) {
	if err := in.CheckKey(ctx); err != nil {
		return 0, err
	}
	jobs, err := in.jobRows(ctx)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, j := range jobs {
		kinds := []string{"saved"}
		switch j.Status {
		case "Applied":
			kinds = append(kinds, "applied")
		case "Interviewing":
			kinds = append(kinds, "applied", "interviewing")
		case "Offered":
			kinds = append(kinds, "applied", "interviewing", "offered")
		case "Rejected":
			kinds = append(kinds, "applied", "rejected")
		}
		if j.Trashed {
			kinds = append(kinds, "trashed")
		}
		traits := j.Traits
		for _, kind := range kinds {
			ok, err := in.addSignal(ctx, kind, in.c.Lookup("job", fmt.Sprint(j.ID), kind), signalBody{JobID: j.ID, Traits: &traits})
			if err != nil {
				return added, err
			}
			if ok {
				added++
			}
		}
	}
	return added, nil
}

func (in *Intel) addSignal(ctx context.Context, kind, dedupe string, body signalBody) (bool, error) {
	sealed, err := in.seal(body)
	if err != nil {
		return false, err
	}
	var dd any
	if dedupe != "" {
		dd = dedupe
	}
	res, err := in.s.db.ExecContext(ctx, `INSERT OR IGNORE INTO intel_signals (kind, dedupe, created_at, sealed) VALUES (?, ?, ?, ?)`,
		kind, dd, now(), sealed)
	if err != nil {
		return false, mapErr(err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Feedback records that the person likes or dislikes a job, the clearest signal there is.
// Saying it again about the same job replaces the earlier answer.
func (in *Intel) Feedback(ctx context.Context, jobID int64, polarity int, note string) error {
	if err := in.CheckKey(ctx); err != nil {
		return err
	}
	rows, err := in.jobRows(ctx)
	if err != nil {
		return err
	}
	var job *jobRow
	for i := range rows {
		if rows[i].ID == jobID {
			job = &rows[i]
		}
	}
	if job == nil {
		return ErrNotFound
	}
	kind := "like"
	if polarity < 0 {
		kind = "dislike"
	}
	return in.s.WithTx(ctx, func(tx *Store) error {
		inner := &Intel{s: tx, c: in.c}
		if _, err := tx.db.ExecContext(ctx, `DELETE FROM intel_signals WHERE dedupe IN (?, ?)`,
			in.c.Lookup("feedback", fmt.Sprint(jobID), "like"), in.c.Lookup("feedback", fmt.Sprint(jobID), "dislike")); err != nil {
			return mapErr(err)
		}
		_, err := inner.addSignal(ctx, kind, in.c.Lookup("feedback", fmt.Sprint(jobID), kind),
			signalBody{JobID: jobID, Traits: &job.Traits, Note: strings.TrimSpace(note)})
		return err
	})
}

// ---------- skills and preferences ----------

// IntelSkill is a skill the person is working on.
type IntelSkill struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	Since     string `json:"since"`
	AtWork    bool   `json:"at_work"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// SkillStatuses are the stages of learning a skill.
var SkillStatuses = map[string]bool{"learning": true, "want": true, "practiced": true}

// PutSkill adds a skill, or changes the status and note of one already there.
func (in *Intel) PutSkill(ctx context.Context, name, status, note string) (IntelSkill, error) {
	return in.PutSkillDated(ctx, name, status, note, "", false)
}

// PutSkillDated is PutSkill that also records when the person started on the skill and whether they use
// it at work. A blank day means the day it was added.
func (in *Intel) PutSkillDated(ctx context.Context, name, status, note, since string, atWork bool) (IntelSkill, error) {
	name = strings.TrimSpace(name)
	since = strings.TrimSpace(since)
	if _, ok := parseDay(since); !ok {
		since = ""
	}
	if err := in.CheckKey(ctx); err != nil {
		return IntelSkill{}, err
	}
	sealed, err := in.seal(skillBody{Name: name, Note: strings.TrimSpace(note), Since: since, AtWork: atWork})
	if err != nil {
		return IntelSkill{}, err
	}
	ts := now()
	_, err = in.s.db.ExecContext(ctx, `INSERT INTO intel_skills (key_hash, status, created_at, updated_at, sealed) VALUES (?, ?, ?, ?, ?)
  ON CONFLICT(key_hash) DO UPDATE SET status = excluded.status, updated_at = excluded.updated_at, sealed = excluded.sealed`,
		in.c.Lookup("skill", name), status, ts, ts, sealed)
	if err != nil {
		return IntelSkill{}, mapErr(err)
	}
	var id int64
	if err := in.s.db.QueryRowContext(ctx, `SELECT id FROM intel_skills WHERE key_hash = ?`, in.c.Lookup("skill", name)).Scan(&id); err != nil {
		return IntelSkill{}, mapErr(err)
	}
	skills, err := in.Skills(ctx)
	if err != nil {
		return IntelSkill{}, err
	}
	for _, sk := range skills {
		if sk.ID == id {
			return sk, nil
		}
	}
	return IntelSkill{}, ErrNotFound
}

// Skills lists the skills the person tracks, newest change first.
func (in *Intel) Skills(ctx context.Context) ([]IntelSkill, error) {
	rows, err := in.s.db.QueryContext(ctx, `SELECT id, status, created_at, updated_at, sealed FROM intel_skills ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []IntelSkill{}
	for rows.Next() {
		var sk IntelSkill
		var sealed []byte
		if err := rows.Scan(&sk.ID, &sk.Status, &sk.CreatedAt, &sk.UpdatedAt, &sealed); err != nil {
			return nil, err
		}
		var body skillBody
		if err := in.open(sealed, &body); err != nil {
			return nil, err
		}
		sk.Name, sk.Note, sk.Since, sk.AtWork = body.Name, body.Note, body.Since, body.AtWork
		out = append(out, sk)
	}
	return out, mapErr(rows.Err())
}

// DeleteSkill removes a tracked skill.
func (in *Intel) DeleteSkill(ctx context.Context, id int64) error {
	return in.deleteByID(ctx, "intel_skills", id)
}

func (in *Intel) deleteByID(ctx context.Context, table string, id int64) error {
	// table is one of two literals from this file.
	res, err := in.s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// IntelPreference is a stated like or dislike.
type IntelPreference struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Value     string `json:"value"`
	Polarity  int    `json:"polarity"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

// PreferenceKinds are the things a preference can be about.
var PreferenceKinds = map[string]bool{"skill": true, "company": true, "mode": true, "place": true, "word": true}

// PutPreference records a like (polarity 1) or dislike (-1). Saying it again about the same thing
// changes the answer instead of adding a second row.
func (in *Intel) PutPreference(ctx context.Context, kind, value string, polarity int, note string) (IntelPreference, error) {
	value = strings.TrimSpace(value)
	if err := in.CheckKey(ctx); err != nil {
		return IntelPreference{}, err
	}
	sealed, err := in.seal(prefBody{Value: value, Note: strings.TrimSpace(note)})
	if err != nil {
		return IntelPreference{}, err
	}
	key := in.c.Lookup("pref", kind, value)
	_, err = in.s.db.ExecContext(ctx, `INSERT INTO intel_preferences (key_hash, trait_kind, polarity, created_at, sealed) VALUES (?, ?, ?, ?, ?)
  ON CONFLICT(key_hash) DO UPDATE SET polarity = excluded.polarity, sealed = excluded.sealed`, key, kind, polarity, now(), sealed)
	if err != nil {
		return IntelPreference{}, mapErr(err)
	}
	prefs, err := in.Preferences(ctx)
	if err != nil {
		return IntelPreference{}, err
	}
	for _, p := range prefs {
		if strings.EqualFold(p.Value, value) && p.Kind == kind {
			return p, nil
		}
	}
	return IntelPreference{}, ErrNotFound
}

// Preferences lists the stated likes and dislikes, newest first.
func (in *Intel) Preferences(ctx context.Context) ([]IntelPreference, error) {
	rows, err := in.s.db.QueryContext(ctx, `SELECT id, trait_kind, polarity, created_at, sealed FROM intel_preferences ORDER BY id DESC`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []IntelPreference{}
	for rows.Next() {
		var p IntelPreference
		var sealed []byte
		if err := rows.Scan(&p.ID, &p.Kind, &p.Polarity, &p.CreatedAt, &sealed); err != nil {
			return nil, err
		}
		var body prefBody
		if err := in.open(sealed, &body); err != nil {
			return nil, err
		}
		p.Value, p.Note = body.Value, body.Note
		out = append(out, p)
	}
	return out, mapErr(rows.Err())
}

// DeletePreference removes a stated like or dislike.
func (in *Intel) DeletePreference(ctx context.Context, id int64) error {
	return in.deleteByID(ctx, "intel_preferences", id)
}

// Forget deletes everything learned and every skill and preference. The jobs and applications it was
// learned from are not touched, so a later sync would learn again; turn learning off to stop that.
func (in *Intel) Forget(ctx context.Context) error {
	return in.s.WithTx(ctx, func(tx *Store) error {
		for _, t := range []string{"intel_signals", "intel_skills", "intel_preferences", "intel_mutes", "intel_wins", "intel_meta"} {
			if _, err := tx.db.ExecContext(ctx, `DELETE FROM `+t); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

// ---------- what was learned ----------

// Affinity is how strongly one trait pulls the person toward (positive) or away from (negative) a job.
type Affinity struct {
	Kind   string  `json:"kind"` // skill, company, mode, place, word
	Label  string  `json:"label"`
	Weight float64 `json:"weight"`
	Count  int     `json:"count"` // how many jobs or statements it comes from
	// Evidence is how many signals of each kind back this trait ("saved": 3, "trashed": 1), so the person
	// can see why Intel thinks what it thinks.
	Evidence map[string]int `json:"evidence,omitempty"`
	Last     string         `json:"last,omitempty"` // the day of the newest signal behind it
	key      string
	recent   float64 // weight from the last 45 days, to spot a change of taste
	older    float64
}

// decayHalfLife is how many days it takes a signal to count half as much. Taste moves, so what the
// person did last week says more than what they did last year; a floor keeps old signals from vanishing.
const decayHalfLife = 120.0
const decayFloor = 0.25
const recentDays = 45.0

func decay(ageDays float64) float64 {
	if ageDays <= 0 {
		return 1
	}
	return math.Max(decayFloor, math.Pow(0.5, ageDays/decayHalfLife))
}

var titleStop = map[string]bool{"the": true, "and": true, "for": true, "with": true, "at": true, "of": true, "in": true, "to": true, "a": true,
	"an": true, "or": true, "remote": true, "hybrid": true, "onsite": true, "on-site": true, "ii": true, "iii": true, "i": true}

// traitKeys lists the traits of a job as (kind, label) pairs, each with the weight multiplier for how
// much a trait of that kind tells about taste.
type traitRef struct {
	kind, label string
	mult        float64
}

func traitsOf(t Traits) []traitRef {
	var out []traitRef
	for _, s := range t.Skills {
		out = append(out, traitRef{"skill", s, 1})
	}
	if t.Company != "" {
		out = append(out, traitRef{"company", t.Company, 0.7})
	}
	if t.WorkMode != "" {
		out = append(out, traitRef{"mode", strings.ToLower(t.WorkMode), 1.5})
	}
	if t.Location != "" {
		out = append(out, traitRef{"place", t.Location, 0.6})
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(t.Title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '#' || r == '-')
	}) {
		if len(w) >= 3 && !titleStop[w] {
			out = append(out, traitRef{"word", w, 0.7})
		}
	}
	return out
}

func affinityKey(kind, label string) string {
	return kind + ":" + strings.ToLower(strings.TrimSpace(label))
}

// Model is everything learned, ready to rank jobs and to describe the person to the writing model.
type Model struct {
	Affinities map[string]*Affinity
	Signals    int
	muted      map[string]bool
	// scale is how much total pull moves a score most of the way to 0 or 100. It grows with how much has
	// been learned, so a person with hundreds of signals does not see every job rated 100.
	scale float64
}

// Build reads every signal and preference and sums them into affinities. When the signals cannot be
// opened it returns ErrLocked.
func (in *Intel) Build(ctx context.Context) (*Model, error) {
	m := &Model{Affinities: map[string]*Affinity{}}
	mutes, err := in.Mutes(ctx)
	if err != nil {
		return nil, err
	}
	m.muted = map[string]bool{}
	for _, mu := range mutes {
		m.muted[affinityKey(mu.Kind, mu.Label)] = true
	}
	rows, err := in.s.db.QueryContext(ctx, `SELECT kind, created_at, sealed FROM intel_signals`)
	if err != nil {
		return nil, mapErr(err)
	}
	clock := time.Now().UTC()
	for rows.Next() {
		var kind, created string
		var sealed []byte
		if err := rows.Scan(&kind, &created, &sealed); err != nil {
			rows.Close()
			return nil, err
		}
		var body signalBody
		if err := in.open(sealed, &body); err != nil {
			rows.Close()
			return nil, err
		}
		m.Signals++
		if body.Traits == nil {
			continue
		}
		var age float64
		day, hasDay := parseDay(created)
		if hasDay {
			age = clock.Sub(day).Hours() / 24
		}
		for _, t := range traitsOf(*body.Traits) {
			m.addSignal(t.kind, t.label, signalWeight[kind]*t.mult*decay(age), kind, day, age <= recentDays)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, mapErr(err)
	}
	prefs, err := in.Preferences(ctx)
	if err != nil {
		return nil, err
	}
	// Something the person said outright wins over what was inferred: it adds its weight, and when the
	// inferred pull points the other way it replaces it, so "I dislike on-site" shows as a dislike even after
	// three on-site jobs were saved.
	for _, p := range prefs {
		want := float64(p.Polarity) * preferenceWeight
		if a := m.Affinities[affinityKey(p.Kind, p.Value)]; a != nil && a.Weight*want < 0 {
			a.Weight = want
			a.Count++
			continue
		}
		m.add(p.Kind, p.Value, want)
	}
	var pull float64
	for _, a := range m.Affinities {
		if a.Weight > 0 {
			pull += a.Weight
		}
	}
	m.scale = math.Max(12, pull*0.3)
	return m, nil
}

// addSignal adds what one signal says about a trait, and notes the evidence. A muted trait is skipped.
func (m *Model) addSignal(kind, label string, w float64, signal string, day time.Time, recent bool) {
	if w == 0 || m.muted[affinityKey(kind, label)] {
		return
	}
	m.add(kind, label, w)
	a := m.Affinities[affinityKey(kind, label)]
	if a.Evidence == nil {
		a.Evidence = map[string]int{}
	}
	a.Evidence[signal]++
	if !day.IsZero() {
		if d := day.Format("2006-01-02"); d > a.Last {
			a.Last = d
		}
	}
	if recent {
		a.recent += w
	} else {
		a.older += w
	}
}

func (m *Model) add(kind, label string, w float64) {
	if w == 0 {
		return
	}
	k := affinityKey(kind, label)
	a := m.Affinities[k]
	if a == nil {
		a = &Affinity{Kind: kind, Label: label, key: k}
		m.Affinities[k] = a
	}
	a.Weight += w
	a.Count++
}

// Ranked returns the affinities strongest first: likes (positive) when likes is true, else dislikes.
func (m *Model) Ranked(likes bool, kinds ...string) []Affinity {
	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	var out []Affinity
	for _, a := range m.Affinities {
		if len(want) > 0 && !want[a.Kind] {
			continue
		}
		if (likes && a.Weight > 0.5) || (!likes && a.Weight < -0.5) {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if likes && out[i].Weight != out[j].Weight {
			return out[i].Weight > out[j].Weight
		}
		if !likes && out[i].Weight != out[j].Weight {
			return out[i].Weight < out[j].Weight
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// Score rates a job 0 to 100 against what was learned, with the traits that moved it most. 50 means
// nothing known pulls either way.
func (m *Model) Score(t Traits) (int, []string) {
	var sum float64
	type why struct {
		label string
		w     float64
	}
	var reasons []why
	for _, ref := range traitsOf(t) {
		if a := m.Affinities[affinityKey(ref.kind, ref.label)]; a != nil {
			sum += a.Weight
			reasons = append(reasons, why{ref.label, a.Weight})
		}
	}
	sort.Slice(reasons, func(i, j int) bool { return math.Abs(reasons[i].w) > math.Abs(reasons[j].w) })
	var out []string
	for _, r := range reasons {
		if len(out) == 4 {
			break
		}
		sign := "+"
		if r.w < 0 {
			sign = "−"
		}
		out = append(out, sign+" "+r.label)
	}
	return int(math.Round(50 + 50*math.Tanh(sum/math.Max(m.scale, 12)))), out
}

// ---------- the overview ----------

// Match is a job ranked against what was learned.
type Match struct {
	JobID   int64    `json:"job_id"`
	Title   string   `json:"title"`
	Company string   `json:"company"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
	Status  string   `json:"status"`
	Opinion int      `json:"opinion"` // 1 liked, -1 disliked, 0 none given
}

// SkillDemand is a skill the saved jobs ask for.
type SkillDemand struct {
	Name     string `json:"name"`
	Jobs     int    `json:"jobs"`
	Have     bool   `json:"have"`
	Learning string `json:"learning"` // the tracked status, or ""
}

// Week is one week of activity.
type Week struct {
	Start     string `json:"start"` // the Monday, YYYY-MM-DD
	Found     int    `json:"found"`
	Applied   int    `json:"applied"`
	AutoFound int    `json:"auto_found"`
}

// Count is a label with a number.
type Count struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Stats is the numbers and chart data for the page.
type Stats struct {
	Jobs         int           `json:"jobs"`
	Applied      int           `json:"applied"`
	Interviews   int           `json:"interviews"`
	Offers       int           `json:"offers"`
	Rejected     int           `json:"rejected"`
	ResponseRate float64       `json:"response_rate"` // of applications, how many moved past Applied
	MedianPay    int64         `json:"median_pay"`
	Weeks        []Week        `json:"weeks"`
	Funnel       []Count       `json:"funnel"`
	WorkModes    []Count       `json:"work_modes"`
	Sources      []Count       `json:"sources"`
	Skills       []SkillDemand `json:"skills"`
	Schedules    int           `json:"schedules"`
	Checks       int           `json:"checks"`
	CheckFinds   int           `json:"check_finds"`
	PayTrend     []PayPoint    `json:"pay_trend"`
}

// Overview is everything the Intelligence page shows.
type Overview struct {
	Learning    bool              `json:"learning"`
	Signals     int               `json:"signals"`
	Stats       Stats             `json:"stats"`
	Likes       []Affinity        `json:"likes"`
	Dislikes    []Affinity        `json:"dislikes"`
	Have        []string          `json:"have"`
	Tracked     []IntelSkill      `json:"tracked"`
	Gaps        []SkillDemand     `json:"gaps"`
	Preferences []IntelPreference `json:"preferences"`
	Matches     []Match           `json:"matches"`
	Brief       string            `json:"brief"`
	Muted       []IntelMute       `json:"muted"`
	Drift       Drift             `json:"drift"`
	Passes      []Pass            `json:"passes"`
	Timeline    []TimelineQuarter `json:"timeline"`
	Health      Health            `json:"health"`
	Digest      Digest            `json:"digest"`
	Career      Career            `json:"career"`
	Landing     *LandSuggestion   `json:"landing"`
	Leverage    *Leverage         `json:"leverage"`
	Wins        []IntelWin        `json:"wins"`
}

func weekStart(t time.Time) string {
	t = t.UTC()
	d := (int(t.Weekday()) + 6) % 7
	return t.AddDate(0, 0, -d).Format("2006-01-02")
}

func parseDay(s string) (time.Time, bool) {
	if len(s) < 10 {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", s[:10])
	return t, err == nil
}

func counts(m map[string]int, limit int) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Overview syncs, then builds the page's data. learning says whether new signals are being learned.
func (in *Intel) Overview(ctx context.Context, learning bool) (Overview, error) {
	if err := in.CheckKey(ctx); err != nil {
		return Overview{}, err
	}
	if learning {
		if _, err := in.Sync(ctx); err != nil {
			return Overview{}, err
		}
	}
	model, err := in.Build(ctx)
	if err != nil {
		return Overview{}, err
	}
	jobs, err := in.jobRows(ctx)
	if err != nil {
		return Overview{}, err
	}
	tracked, err := in.Skills(ctx)
	if err != nil {
		return Overview{}, err
	}
	prefs, err := in.Preferences(ctx)
	if err != nil {
		return Overview{}, err
	}
	opinions, err := in.opinions(ctx)
	if err != nil {
		return Overview{}, err
	}
	var have []string
	if master, err := in.s.GetMaster(ctx); err == nil {
		have = master.Skills()
	}
	if have == nil {
		have = []string{}
	}
	haveSet := map[string]bool{}
	for _, h := range have {
		haveSet[strings.ToLower(strings.TrimSpace(h))] = true
	}
	trackedBy := map[string]string{}
	for _, t := range tracked {
		trackedBy[strings.ToLower(t.Name)] = t.Status
	}

	st := Stats{Weeks: weeksBack(12)}
	weekIdx := map[string]int{}
	for i, w := range st.Weeks {
		weekIdx[w.Start] = i
	}
	modes, sources := map[string]int{}, map[string]int{}
	demand, labels := map[string]int{}, map[string]string{}
	var pays []int64
	var matches []Match
	for _, j := range jobs {
		if j.Trashed {
			continue
		}
		st.Jobs++
		if t, ok := parseDay(j.CreatedAt); ok {
			if i, ok := weekIdx[weekStart(t)]; ok {
				st.Weeks[i].Found++
				if j.Source != "" && j.Source != "pasted" && j.Source != "manual" {
					st.Weeks[i].AutoFound++
				}
			}
		}
		if j.Traits.WorkMode != "" {
			modes[strings.ToLower(j.Traits.WorkMode)]++
		}
		if j.Source != "" {
			sources[j.Source]++
		}
		if j.Traits.PayMin > 0 || j.Traits.PayMax > 0 {
			lo, hi := j.Traits.PayMin, j.Traits.PayMax
			if lo == 0 {
				lo = hi
			}
			if hi == 0 {
				hi = lo
			}
			pays = append(pays, (lo+hi)/2)
		}
		for _, s := range j.Traits.Skills {
			k := strings.ToLower(s)
			demand[k]++
			if labels[k] == "" {
				labels[k] = s
			}
		}
		switch j.Status {
		case "Applied":
			st.Applied++
		case "Interviewing":
			st.Applied++
			st.Interviews++
		case "Offered":
			st.Applied++
			st.Interviews++
			st.Offers++
		case "Rejected":
			st.Applied++
			st.Rejected++
		}
		if j.Archived || j.Status == "Applied" || j.Status == "Interviewing" || j.Status == "Offered" || j.Status == "Rejected" {
			continue
		}
		score, reasons := model.Score(j.Traits)
		matches = append(matches, Match{JobID: j.ID, Title: j.Traits.Title, Company: j.Traits.Company, Score: score,
			Reasons: reasons, Status: j.Status, Opinion: opinions[j.ID]})
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	if len(matches) > 8 {
		matches = matches[:8]
	}
	if matches == nil {
		matches = []Match{}
	}
	if st.Applied > 0 {
		st.ResponseRate = float64(st.Interviews+st.Rejected) / float64(st.Applied)
	}
	if len(pays) > 0 {
		sort.Slice(pays, func(i, j int) bool { return pays[i] < pays[j] })
		st.MedianPay = pays[len(pays)/2]
	}
	st.Funnel = []Count{{"Saved", st.Jobs}, {"Applied", st.Applied}, {"Interviewing", st.Interviews}, {"Offered", st.Offers}}
	st.WorkModes, st.Sources = counts(modes, 6), counts(sources, 6)
	if err := in.automationStats(ctx, &st); err != nil {
		return Overview{}, err
	}
	if err := in.fillApplied(ctx, &st); err != nil {
		return Overview{}, err
	}
	var gaps, top []SkillDemand
	for k, n := range demand {
		d := SkillDemand{Name: labels[k], Jobs: n, Have: haveSet[k], Learning: trackedBy[k]}
		top = append(top, d)
		if !d.Have {
			gaps = append(gaps, d)
		}
	}
	byDemand := func(l []SkillDemand) {
		sort.Slice(l, func(i, j int) bool {
			if l[i].Jobs != l[j].Jobs {
				return l[i].Jobs > l[j].Jobs
			}
			return l[i].Name < l[j].Name
		})
	}
	byDemand(top)
	byDemand(gaps)
	if len(top) > 10 {
		top = top[:10]
	}
	if len(gaps) > 8 {
		gaps = gaps[:8]
	}
	st.Skills = top
	if gaps == nil {
		gaps = []SkillDemand{}
	}
	if st.Skills == nil {
		st.Skills = []SkillDemand{}
	}
	likes, dislikes := model.Ranked(true), model.Ranked(false)
	if len(likes) > 12 {
		likes = likes[:12]
	}
	if len(dislikes) > 12 {
		dislikes = dislikes[:12]
	}
	ov := Overview{Learning: learning, Signals: model.Signals, Stats: st, Likes: nz(likes), Dislikes: nz(dislikes), Have: have,
		Tracked: tracked, Gaps: gaps, Preferences: prefs, Matches: matches}
	ov.Brief = in.briefFrom(model, have, tracked, prefs)
	if err := in.extend(ctx, &ov, model, jobs, prefs); err != nil {
		return Overview{}, err
	}
	return ov, nil
}

func nz(a []Affinity) []Affinity {
	if a == nil {
		return []Affinity{}
	}
	return a
}

func weeksBack(n int) []Week {
	start, _ := time.Parse("2006-01-02", weekStart(time.Now()))
	out := make([]Week, n)
	for i := 0; i < n; i++ {
		out[i].Start = start.AddDate(0, 0, -7*(n-1-i)).Format("2006-01-02")
	}
	return out
}

// opinions maps job id to the last like (1) or dislike (-1) the person gave it.
func (in *Intel) opinions(ctx context.Context) (map[int64]int, error) {
	out := map[int64]int{}
	rows, err := in.s.db.QueryContext(ctx, `SELECT kind, sealed FROM intel_signals WHERE kind IN ('like','dislike') ORDER BY id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var sealed []byte
		if err := rows.Scan(&kind, &sealed); err != nil {
			return nil, err
		}
		var body signalBody
		if err := in.open(sealed, &body); err != nil {
			return nil, err
		}
		out[body.JobID] = 1
		if kind == "dislike" {
			out[body.JobID] = -1
		}
	}
	return out, mapErr(rows.Err())
}

// automationStats fills the search-automation numbers and the weekly weight of scheduled finds.
func (in *Intel) automationStats(ctx context.Context, st *Stats) error {
	if err := in.s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM saved_search_schedules`).Scan(&st.Schedules); err != nil {
		return mapErr(err)
	}
	return mapErr(in.s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(new_count), 0) FROM saved_search_runs WHERE error = ''`).
		Scan(&st.Checks, &st.CheckFinds))
}

// Applied-by-week needs the application dates, which live in the applications table.
func (in *Intel) fillApplied(ctx context.Context, st *Stats) error {
	rows, err := in.s.db.QueryContext(ctx, `SELECT date_applied FROM applications WHERE date_applied IS NOT NULL AND archived_at IS NULL`)
	if err != nil {
		return mapErr(err)
	}
	defer rows.Close()
	idx := map[string]int{}
	for i, w := range st.Weeks {
		idx[w.Start] = i
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return err
		}
		if t, ok := parseDay(d); ok {
			if i, ok := idx[weekStart(t)]; ok {
				st.Weeks[i].Applied++
			}
		}
	}
	return mapErr(rows.Err())
}

// ---------- the brief ----------

// Brief returns the short plain-text description of the person that the writing model can read.
func (in *Intel) Brief(ctx context.Context) (string, error) {
	if err := in.CheckKey(ctx); err != nil {
		return "", err
	}
	model, err := in.Build(ctx)
	if err != nil {
		return "", err
	}
	tracked, err := in.Skills(ctx)
	if err != nil {
		return "", err
	}
	prefs, err := in.Preferences(ctx)
	if err != nil {
		return "", err
	}
	var have []string
	if master, err := in.s.GetMaster(ctx); err == nil {
		have = master.Skills()
	}
	return in.briefFrom(model, have, tracked, prefs), nil
}

func labelsOf(a []Affinity, n int) string {
	var out []string
	for i, x := range a {
		if i == n {
			break
		}
		out = append(out, x.Label)
	}
	return strings.Join(out, ", ")
}

func (in *Intel) briefFrom(m *Model, have []string, tracked []IntelSkill, prefs []IntelPreference) string {
	var lines []string
	if v := labelsOf(m.Ranked(true, "mode"), 3); v != "" {
		lines = append(lines, "Prefers work modes: "+v+".")
	}
	if v := labelsOf(m.Ranked(true, "skill"), 8); v != "" {
		lines = append(lines, "Drawn to roles using: "+v+".")
	}
	if v := labelsOf(m.Ranked(true, "word"), 5); v != "" {
		lines = append(lines, "Drawn to titles with: "+v+".")
	}
	if v := labelsOf(m.Ranked(false), 8); v != "" {
		lines = append(lines, "Avoids: "+v+".")
	}
	var learning []string
	for _, t := range tracked {
		if t.Status == "learning" || t.Status == "want" {
			learning = append(learning, t.Name)
		}
	}
	if len(learning) > 0 {
		lines = append(lines, "Learning or wants to learn: "+strings.Join(learning, ", ")+".")
	}
	if len(have) > 0 {
		if len(have) > 15 {
			have = have[:15]
		}
		lines = append(lines, "Skills already on the resume: "+strings.Join(have, ", ")+".")
	}
	for _, p := range prefs {
		if p.Note != "" {
			lines = append(lines, fmt.Sprintf("Note about %s: %s", p.Value, p.Note))
		}
	}
	return strings.Join(lines, "\n")
}

// extend fills in the parts of the overview that look past the signals: the career record, the wins,
// and the patterns in how the person searches.
func (in *Intel) extend(ctx context.Context, ov *Overview, model *Model, jobs []jobRow, prefs []IntelPreference) error {
	var err error
	if ov.Muted, err = in.Mutes(ctx); err != nil {
		return err
	}
	if ov.Wins, err = in.Wins(ctx); err != nil {
		return err
	}
	if ov.Career, err = in.GetCareer(ctx); err != nil {
		return err
	}
	if ov.Health, err = in.health(ctx, jobs); err != nil {
		return err
	}
	ov.Drift = model.drift()
	ov.Passes = passes(jobs, prefs, model.muted)
	ov.Timeline = timeline(ov.Tracked)
	ov.Stats.PayTrend = payTrend(jobs, ov.Stats.Weeks)
	ov.Digest = in.digest(ctx, model, jobs, ov.Wins)
	ov.Landing = in.suggestLanding(jobs)
	ov.Leverage = in.leverage(model, jobs, ov.Career)
	return nil
}
