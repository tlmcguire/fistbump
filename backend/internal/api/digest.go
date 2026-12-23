package api

// Item 97: the weekly reflection digest. One deterministic card per Monday-start (UTC) week built from
// data already on this computer: applications sent, responses (the timeline's definition), interviews,
// offers, new matches from saved searches, tailored resumes and follow-up drafts, compared with the
// previous week and the four weeks before it. A generated week is stored as digests/YYYY-Www.html and
// .csv in the data folder (newest 26 kept). Opt-in: digest.enabled is off until the person turns it on.
// Nothing here calls a model or the network, and the wording never scolds.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// digestKeep is how many weeks of files stay on disk.
const digestKeep = 26

// digestMetrics are the counts for one week.
type digestMetrics struct {
	Applied    int `json:"applied"`
	Responses  int `json:"responses"`
	Interviews int `json:"interviews"`
	Offers     int `json:"offers"`
	NewMatches int `json:"new_matches"`
	Tailored   int `json:"tailored_resumes"`
	Followups  int `json:"follow_ups"`
}

// activity is the effort-shaped part of the week (matches arrive by themselves, so they are left out).
func (m digestMetrics) activity() int {
	return m.Applied + m.Responses + m.Interviews + m.Offers + m.Tailored + m.Followups
}

func (m digestMetrics) values() [7]int {
	return [7]int{m.Applied, m.Responses, m.Interviews, m.Offers, m.NewMatches, m.Tailored, m.Followups}
}

// digestKeys name the seven metrics in values() order; they are also the label keys.
var digestKeys = [7]string{"applied", "responses", "interviews", "offers", "new_matches", "tailored_resumes", "follow_ups"}

type digestApplied struct {
	Company string `json:"company"`
	Title   string `json:"title"`
	Date    string `json:"date"`
}

type digestFiles struct {
	HTML string `json:"html,omitempty"`
	CSV  string `json:"csv,omitempty"`
}

// weeklyDigest is the card. Momentum is a code ("fresh", "quiet", "lighter", "steady", "up"); the words
// for it come from the label tables, in the reader's language.
type weeklyDigest struct {
	Week        string             `json:"week"`  // ISO week, "2026-W51"
	Start       string             `json:"start"` // Monday
	End         string             `json:"end"`   // Sunday
	Closed      bool               `json:"closed"`
	Current     digestMetrics      `json:"current"`
	Previous    digestMetrics      `json:"previous"`
	Average4    map[string]float64 `json:"average_4_weeks"`
	Change      map[string]int     `json:"change"`
	Momentum    string             `json:"momentum"`
	AppliedTo   []digestApplied    `json:"applied_to"`
	Stored      bool               `json:"stored"`
	Files       *digestFiles       `json:"files,omitempty"`
	GeneratedAt string             `json:"generated_at,omitempty"`
}

var weekIDPattern = regexp.MustCompile(`^(\d{4})-W(\d{2})$`)

// weekID is the ISO week label of the week starting on monday.
func weekID(monday time.Time) string {
	y, w := monday.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", y, w)
}

// parseWeekID returns the Monday 00:00 UTC of an ISO week label.
func parseWeekID(id string) (time.Time, error) {
	m := weekIDPattern.FindStringSubmatch(id)
	if m == nil {
		return time.Time{}, errors.New("week must look like 2026-W51")
	}
	var year, week int
	fmt.Sscanf(m[1], "%d", &year)
	fmt.Sscanf(m[2], "%d", &week)
	if year < 2000 || year > 2200 || week < 1 || week > 53 {
		return time.Time{}, errors.New("week is out of range")
	}
	// January 4th is always in ISO week 1.
	jan4 := time.Date(year, 1, 4, 0, 0, 0, 0, time.UTC)
	monday := weekStart(jan4).AddDate(0, 0, (week-1)*7)
	if weekID(monday) != id {
		return time.Time{}, errors.New("that week does not exist")
	}
	return monday, nil
}

// lastClosedWeek is the Monday of the most recent complete week before now.
func lastClosedWeek(now time.Time) time.Time { return weekStart(now).AddDate(0, 0, -7) }

// digestData is everything the builder reads, loaded once so five weeks cost one pass.
type digestData struct {
	apps   []models.Application
	events map[int64][]models.ApplicationEvent
}

func (s *Server) loadDigestData(ctx context.Context) (digestData, error) {
	apps, err := s.store.ListApplications(ctx, store.ApplicationFilter{Archived: "include"})
	if err != nil {
		return digestData{}, err
	}
	all, err := s.store.AllApplicationEvents(ctx)
	if err != nil {
		return digestData{}, err
	}
	byApp := map[int64][]models.ApplicationEvent{}
	for _, e := range all {
		byApp[e.ApplicationID] = append(byApp[e.ApplicationID], e)
	}
	return digestData{apps: apps, events: byApp}, nil
}

// weekMetrics counts one week. Applied and responses use the timeline's cohort definition (applications
// whose date_applied falls in the week, and how many of those reached Interviewing or Offered).
// Interviews and offers count applications that moved into that stage during the week.
func (s *Server) weekMetrics(ctx context.Context, d digestData, monday time.Time) (digestMetrics, []digestApplied, error) {
	var m digestMetrics
	var list []digestApplied
	from := monday.Format(stampLayoutAPI)
	next := monday.AddDate(0, 0, 7)
	to := next.Format(stampLayoutAPI)
	for _, a := range d.apps {
		if a.DateApplied != nil {
			if day, err := time.Parse(dayLayout, *a.DateApplied); err == nil && !day.Before(monday) && day.Before(next) {
				m.Applied++
				list = append(list, digestApplied{Company: a.CompanyName, Title: a.PositionTitle, Date: *a.DateApplied})
				if reachedInterviewingOrOffered(a, d.events[a.ID]) {
					m.Responses++
				}
			}
		}
		interviewed, offered := false, false
		for _, ev := range d.events[a.ID] {
			if ev.Kind != store.AppEventStatus || ev.CreatedAt < from || ev.CreatedAt >= to {
				continue
			}
			switch stageFromStatusDetail(ev.Detail) {
			case "Interviewing":
				interviewed = true
			case "Offered":
				offered = true
			}
		}
		if interviewed {
			m.Interviews++
		}
		if offered {
			m.Offers++
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Date != list[j].Date {
			return list[i].Date < list[j].Date
		}
		return list[i].Company < list[j].Company
	})
	act, err := s.store.DigestActivity(ctx, from, to)
	if err != nil {
		return m, list, err
	}
	m.NewMatches, m.Tailored, m.Followups = act.NewMatches, act.Tailored, act.Followups
	return m, list, nil
}

// momentumOf compares this week's effort with the previous week and the four-week average. It only
// ever describes; "lighter" is phrased as rest, never as falling short.
func momentumOf(cur, prev digestMetrics, avg float64) string {
	a := float64(cur.activity())
	switch {
	case cur.activity() == 0:
		return "quiet"
	case prev.activity() == 0 && avg == 0:
		return "fresh"
	case a >= avg*1.15 && a > float64(prev.activity())*0.9:
		return "up"
	case a <= avg*0.85:
		return "lighter"
	}
	return "steady"
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// buildDigest assembles the card for the week starting on monday.
func (s *Server) buildDigest(ctx context.Context, monday time.Time, now time.Time) (weeklyDigest, error) {
	data, err := s.loadDigestData(ctx)
	if err != nil {
		return weeklyDigest{}, err
	}
	cur, list, err := s.weekMetrics(ctx, data, monday)
	if err != nil {
		return weeklyDigest{}, err
	}
	prev, _, err := s.weekMetrics(ctx, data, monday.AddDate(0, 0, -7))
	if err != nil {
		return weeklyDigest{}, err
	}
	// The four weeks before this one, including the previous week.
	var sums [7]int
	var actSum int
	for i := 1; i <= 4; i++ {
		m, _, err := s.weekMetrics(ctx, data, monday.AddDate(0, 0, -7*i))
		if err != nil {
			return weeklyDigest{}, err
		}
		for k, v := range m.values() {
			sums[k] += v
		}
		actSum += m.activity()
	}
	avg := map[string]float64{}
	change := map[string]int{}
	cv, pv := cur.values(), prev.values()
	for k, key := range digestKeys {
		avg[key] = round1(float64(sums[k]) / 4)
		change[key] = cv[k] - pv[k]
	}
	if list == nil {
		list = []digestApplied{}
	}
	return weeklyDigest{
		Week:      weekID(monday),
		Start:     monday.Format(dayLayout),
		End:       monday.AddDate(0, 0, 6).Format(dayLayout),
		Closed:    !monday.AddDate(0, 0, 7).After(now),
		Current:   cur,
		Previous:  prev,
		Average4:  avg,
		Change:    change,
		Momentum:  momentumOf(cur, prev, float64(actSum)/4),
		AppliedTo: list,
	}, nil
}

// ---------- files ----------

func (s *Server) digestDir() string { return filepath.Join(s.dataDir, "digests") }

// writeDigestFiles stores the HTML and CSV for a digest and prunes to the newest digestKeep weeks. The
// file names come from the validated week label, never from user text.
func (s *Server) writeDigestFiles(d weeklyDigest, lang string) error {
	if s.dataDir == "" {
		return errors.New("no data folder")
	}
	dir := s.digestDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if !weekIDPattern.MatchString(d.Week) {
		return errors.New("bad week")
	}
	for ext, body := range map[string]string{"html": renderDigestHTML(d, lang), "csv": renderDigestCSV(d, lang)} {
		path := filepath.Join(dir, d.Week+"."+ext)
		tmp, err := os.CreateTemp(dir, ".digest-*")
		if err != nil {
			return err
		}
		_, werr := tmp.WriteString(body)
		cerr := tmp.Close()
		if werr != nil || cerr != nil {
			os.Remove(tmp.Name())
			return errors.Join(werr, cerr)
		}
		if err := os.Chmod(tmp.Name(), 0o600); err != nil {
			os.Remove(tmp.Name())
			return err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			os.Remove(tmp.Name())
			return err
		}
	}
	return s.pruneDigests()
}

// storedDigestWeeks lists the week labels that have a file, newest first.
func (s *Server) storedDigestWeeks() []string {
	entries, err := os.ReadDir(s.digestDir())
	if err != nil {
		return []string{}
	}
	seen := map[string]bool{}
	weeks := []string{}
	for _, e := range entries {
		name := e.Name()
		ext := filepath.Ext(name)
		id := strings.TrimSuffix(name, ext)
		if (ext == ".html" || ext == ".csv") && weekIDPattern.MatchString(id) && !seen[id] {
			seen[id] = true
			weeks = append(weeks, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(weeks)))
	return weeks
}

func (s *Server) pruneDigests() error {
	weeks := s.storedDigestWeeks()
	var errs []error
	for i := digestKeep; i < len(weeks); i++ {
		for _, ext := range []string{".html", ".csv"} {
			if err := os.Remove(filepath.Join(s.digestDir(), weeks[i]+ext)); err != nil && !os.IsNotExist(err) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Server) digestStored(week string) bool {
	_, err := os.Stat(filepath.Join(s.digestDir(), week+".html"))
	return err == nil
}

// ---------- settings ----------

func (s *Server) digestSettings(ctx context.Context) (enabled bool, lang string) {
	values, err := s.store.GetSettings(ctx)
	if err != nil {
		return false, "en"
	}
	enabled = values["digest.enabled"] == "on"
	lang, _ = values["digest.language"].(string)
	return enabled, normalizeDigestLang(lang)
}

// ---------- scheduler hook ----------

// maybeAutoDigest runs from the existing scheduler tick: when the digest is on and the last closed week
// has no stored file, it writes one. It reads one setting and one file stat per check, and the check
// itself is throttled to once an hour, so an idle app does no more than it already did.
func (s *Server) maybeAutoDigest(ctx context.Context, now time.Time) {
	if !s.digestCheckDue(now) {
		return
	}
	enabled, lang := s.digestSettings(ctx)
	if !enabled {
		return
	}
	monday := lastClosedWeek(now)
	if s.digestStored(weekID(monday)) {
		return
	}
	if _, err := s.generateDigest(ctx, monday, lang, now); err != nil {
		// Nothing to tell the person; the next hourly check tries again.
		return
	}
}

func (s *Server) digestCheckDue(now time.Time) bool {
	s.digestMu.Lock()
	defer s.digestMu.Unlock()
	if !s.digestChecked.IsZero() && now.Sub(s.digestChecked) < time.Hour {
		return false
	}
	s.digestChecked = now
	return true
}

// generateDigest builds, stores and announces (content-free) one week.
func (s *Server) generateDigest(ctx context.Context, monday time.Time, lang string, now time.Time) (weeklyDigest, error) {
	d, err := s.buildDigest(ctx, monday, now)
	if err != nil {
		return d, err
	}
	existed := s.digestStored(d.Week)
	if err := s.writeDigestFiles(d, lang); err != nil {
		return d, err
	}
	d.Stored = true
	d.GeneratedAt = now.UTC().Format(stampLayoutAPI)
	if !existed && s.events != nil {
		s.events.Publish("weekly_digest", map[string]any{"week": d.Week})
	}
	return d, nil
}

// ---------- handlers ----------

type digestListItem struct {
	Week  string `json:"week"`
	Start string `json:"start"`
	End   string `json:"end"`
}

func weekItem(id string) digestListItem {
	monday, err := parseWeekID(id)
	if err != nil {
		return digestListItem{Week: id}
	}
	return digestListItem{Week: id, Start: monday.Format(dayLayout), End: monday.AddDate(0, 0, 6).Format(dayLayout)}
}

// digestGet handles GET /v1/digest. Without week it lists the stored weeks; with week it returns that
// week's card (computed from the data, so it is always current), and include=files adds the HTML and
// CSV text in the requested lang.
func (s *Server) digestGet(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := r.URL.Query()
	now := time.Now().UTC()
	if q.Get("week") == "" {
		enabled, _ := s.digestSettings(ctx)
		weeks := []digestListItem{}
		for _, id := range s.storedDigestWeeks() {
			weeks = append(weeks, weekItem(id))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":     enabled,
			"current":     weekID(weekStart(now)),
			"last_closed": weekID(lastClosedWeek(now)),
			"weeks":       weeks,
		})
		return nil
	}
	monday, err := s.requestedWeek(q.Get("week"), now)
	if err != nil {
		return err
	}
	d, err := s.buildDigest(ctx, monday, now)
	if err != nil {
		return storeError(err, "Digest")
	}
	d.Stored = s.digestStored(d.Week)
	if q.Get("include") == "files" {
		lang := q.Get("lang")
		if lang == "" {
			_, lang = s.digestSettings(ctx)
		}
		lang = normalizeDigestLang(lang)
		d.Files = &digestFiles{HTML: renderDigestHTML(d, lang), CSV: renderDigestCSV(d, lang)}
	}
	writeJSON(w, http.StatusOK, d)
	return nil
}

func (s *Server) requestedWeek(id string, now time.Time) (time.Time, error) {
	monday, err := parseWeekID(id)
	if err != nil {
		return time.Time{}, validationError("week", err.Error())
	}
	if monday.After(weekStart(now)) {
		return time.Time{}, validationError("week", "That week has not started yet.")
	}
	return monday, nil
}

// digestGenerate handles POST /v1/digest/generate: {week?, lang?}. The default week is the last closed
// one. It works whether or not the automatic digest is on: asking for one is the opt-in.
func (s *Server) digestGenerate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Week string `json:"week"`
		Lang string `json:"lang"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	now := time.Now().UTC()
	monday := lastClosedWeek(now)
	if body.Week != "" {
		var err error
		if monday, err = s.requestedWeek(body.Week, now); err != nil {
			return err
		}
	}
	lang := body.Lang
	if lang == "" {
		_, lang = s.digestSettings(ctx)
	}
	d, err := s.generateDigest(ctx, monday, normalizeDigestLang(lang), now)
	if err != nil {
		return internal()
	}
	writeJSON(w, http.StatusCreated, d)
	return nil
}
