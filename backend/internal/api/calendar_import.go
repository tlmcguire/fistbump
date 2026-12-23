package api

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ics"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 77: calendar invite (.ics) import. Preview parses the file and guesses a company and role
// for each event; apply takes the person's per-row decision (match an application, create one, or
// skip). The file text travels with both calls so the server never trusts client-edited event
// fields, and nothing is stored between them. Re-importing a UID updates its event in place: the
// UID is kept as a marker line in the event's notes, so no schema change is needed.

const maxCalendarImportBody = ics.MaxBytes + 64<<10
const icsMarkerPrefix = "[ics-uid: "

func icsMarker(uid string) string { return icsMarkerPrefix + uid + "]" }

// Words and hosts that name a way of meeting, never an employer.
var meetingWord = regexp.MustCompile(`(?i)\b(zoom|google meet|meet\.google|microsoft teams|teams|webex|gotomeeting|hangouts|whereby|bluejeans|skype|chime|calendly|phone|video|virtual|onsite|on-site|interview|screen|screening|call|chat|meeting|invitation|invite|round|zoom\.us)\b`)

var meetingHosts = []string{"zoom.us", "zoom.com", "meet.google.com", "teams.microsoft.com", "teams.live.com", "webex.com", "gotomeeting.com",
	"whereby.com", "bluejeans.com", "skype.com", "chime.aws", "calendly.com", "hangouts.google.com", "goodtime.io", "greenhouse.io",
	"lever.co", "ashbyhq.com", "workable.com", "icims.com", "smartrecruiters.com", "hirevue.com"}

var freeMail = map[string]bool{"gmail.com": true, "googlemail.com": true, "outlook.com": true, "hotmail.com": true, "live.com": true,
	"yahoo.com": true, "icloud.com": true, "me.com": true, "proton.me": true, "protonmail.com": true, "aol.com": true, "msn.com": true,
	"calendar-notification.google.com": true, "google.com": false}

var twoPartSuffix = map[string]bool{"co.uk": true, "com.au": true, "co.nz": true, "co.jp": true, "com.br": true, "co.in": true, "com.sg": true}

func hostMatches(host string, list []string) bool {
	host = strings.ToLower(host)
	for _, h := range list {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// companyFromDomain turns "mail.acme-labs.com" into "Acme Labs"; "" for hosts that cannot be a company.
func companyFromDomain(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || freeMail[host] || hostMatches(host, meetingHosts) {
		return ""
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return ""
	}
	n := 2
	if len(labels) >= 3 && twoPartSuffix[strings.Join(labels[len(labels)-2:], ".")] {
		n = 3
	}
	name := labels[len(labels)-n]
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

var (
	googleSuffix = regexp.MustCompile(`\s@\s.*$`)
	invitePrefix = regexp.MustCompile(`(?i)^\s*(updated invitation|invitation|accepted|declined|canceled|cancelled|reminder)\s*(with note)?\s*:\s*`)
	reRoleAtCo   = regexp.MustCompile(`(?i)^(.{3,80}?)\s+(?:at|@)\s+(.{2,60})$`)
	reWithCo     = regexp.MustCompile(`(?i)\b(?:interview|call|chat|screen|meeting|conversation|sync|intro)\s+(?:with|at)\s+(?:the\s+)?(?:team\s+at\s+)?(.{2,60})$`)
	reCoFirst    = regexp.MustCompile(`^(.{2,50}?)\s+(?:[-–—:|]|/)\s+(.{2,80})$`)
	reCompanyKV  = regexp.MustCompile(`(?im)^\s*(?:company|employer|organization)\s*[:\-]\s*(.{2,60})$`)
	reRoleKV     = regexp.MustCompile(`(?im)^\s*(?:role|position|job title|title)\s*[:\-]\s*(.{2,80})$`)
	reForRole    = regexp.MustCompile(`(?i)\bfor\s+(?:the\s+)?(.{3,60}?)\s+(?:role|position)\b`)
	reTail       = regexp.MustCompile(`(?i)\s*(?:\(.*|\s[-–—|,]\s.*|\s(?:for|on|with|via|over)\s.*|[.!]+)$`)
)

func cleanCompany(s string) string {
	s = strings.TrimSpace(s)
	s = reTail.ReplaceAllString(s, "")
	s = strings.Trim(s, " \t.,:;-–—|\"'")
	if len(s) < 2 || len(s) > 60 || meetingWord.MatchString(s) {
		return ""
	}
	return s
}

// GuessCompanyRole reads a company and role from an event's summary, description and organizer
// domain. Meeting-platform hosts never count as the company. Either result may be empty.
func guessCompanyRole(ev ics.Event) (company, role string) {
	summary := googleSuffix.ReplaceAllString(invitePrefix.ReplaceAllString(ev.Summary, ""), "")
	summary = strings.TrimSpace(summary)
	if m := reWithCo.FindStringSubmatch(summary); m != nil {
		company = cleanCompany(m[1])
	}
	if company == "" {
		if m := reRoleAtCo.FindStringSubmatch(summary); m != nil {
			if c := cleanCompany(m[2]); c != "" {
				company = c
				if !meetingWord.MatchString(m[1]) || len(strings.Fields(m[1])) > 2 {
					role = strings.TrimSpace(m[1])
				}
			}
		}
	}
	if company == "" {
		if m := reCoFirst.FindStringSubmatch(summary); m != nil {
			if c := cleanCompany(m[1]); c != "" {
				company = c
				if r := strings.TrimSpace(m[2]); !meetingWord.MatchString(r) || len(strings.Fields(r)) > 3 {
					role = r
				}
			}
		}
	}
	if company == "" {
		if m := reCompanyKV.FindStringSubmatch(ev.Description); m != nil {
			company = cleanCompany(m[1])
		}
	}
	if company == "" {
		company = companyFromDomain(domainOf(ev.OrganizerEmail))
	}
	if company == "" && ev.URL != "" {
		if u, err := url.Parse(ev.URL); err == nil {
			company = companyFromDomain(u.Hostname())
		}
	}
	if role == "" {
		if m := reRoleKV.FindStringSubmatch(ev.Description); m != nil {
			role = strings.TrimSpace(m[1])
		} else if m := reForRole.FindStringSubmatch(summary + "\n" + ev.Description); m != nil {
			role = strings.TrimSpace(m[1])
		}
	}
	return company, role
}

func domainOf(email string) string {
	if i := strings.LastIndexByte(email, '@'); i >= 0 {
		return email[i+1:]
	}
	return ""
}

func normCompany(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for _, suf := range []string{"incorporated", "inc", "llc", "ltd", "corp", "corporation", "gmbh", "co"} {
		if len(out) > len(suf)+2 && strings.HasSuffix(out, suf) {
			out = strings.TrimSuffix(out, suf)
			break
		}
	}
	return out
}

var statusRank = map[string]int{"Interviewing": 5, "Applied": 4, "Offered": 3, "Saved": 2, "Rejected": 1}

// matchApplications ranks existing applications whose company matches the guess: exact first, then
// containment; live ones and later stages ahead of archived or earlier ones.
func matchApplications(apps []models.Application, company string) []models.Application {
	want := normCompany(company)
	if len(want) < 2 {
		return nil
	}
	type scored struct {
		a     models.Application
		score int
	}
	var hits []scored
	for _, a := range apps {
		have := normCompany(a.CompanyName)
		sc := 0
		switch {
		case have == want:
			sc = 100
		case len(want) >= 3 && len(have) >= 3 && (strings.Contains(have, want) || strings.Contains(want, have)):
			sc = 50
		default:
			continue
		}
		sc += statusRank[a.Status]
		if a.ArchivedAt != nil {
			sc -= 30
		}
		hits = append(hits, scored{a, sc})
	}
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].score > hits[j-1].score; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := make([]models.Application, 0, 5)
	for _, h := range hits {
		if len(out) == 5 {
			break
		}
		out = append(out, h.a)
	}
	return out
}

func guessKind(ev ics.Event) string {
	t := strings.ToLower(ev.Summary)
	switch {
	case strings.Contains(t, "follow-up") || strings.Contains(t, "follow up") || strings.Contains(t, "followup"):
		return "follow_up"
	case strings.Contains(t, "interview") || strings.Contains(t, "onsite") || strings.Contains(t, "on-site") || strings.Contains(t, "panel"):
		return "interview"
	case strings.Contains(t, "call") || strings.Contains(t, "chat") || strings.Contains(t, "screen") || strings.Contains(t, "intro") || strings.Contains(t, "phone"):
		return "call"
	}
	return "interview"
}

type icsMatch struct {
	ApplicationID int64  `json:"application_id"`
	JobID         int64  `json:"job_id"`
	CompanyName   string `json:"company_name"`
	PositionTitle string `json:"position_title"`
	Status        string `json:"status"`
	Archived      bool   `json:"archived"`
}

func toMatch(a models.Application) icsMatch {
	return icsMatch{a.ID, a.JobID, a.CompanyName, a.PositionTitle, a.Status, a.ArchivedAt != nil}
}

type icsPreviewRow struct {
	Index           int        `json:"index"`
	Event           ics.Event  `json:"event"`
	Kind            string     `json:"kind"`
	GuessCompany    string     `json:"guess_company"`
	GuessRole       string     `json:"guess_role"`
	Match           *icsMatch  `json:"match"`
	Candidates      []icsMatch `json:"candidates"`
	AlreadyImported bool       `json:"already_imported"`
	ExistingEventID int64      `json:"existing_event_id,omitempty"`
}

func readICS(w http.ResponseWriter, r *http.Request) (string, error) {
	var body struct {
		ICS string `json:"ics"`
	}
	if err := decodeJSONLimit(w, r, &body, maxCalendarImportBody); err != nil {
		return "", err
	}
	if strings.TrimSpace(body.ICS) == "" {
		return "", validationError("ics", "provide the calendar file text as ics")
	}
	return body.ICS, nil
}

// calendarImportPreview handles POST /v1/calendar/import/preview: { ics }.
func (s *Server) calendarImportPreview(w http.ResponseWriter, r *http.Request) error {
	text, err := readICS(w, r)
	if err != nil {
		return err
	}
	res, err := ics.Parse(text, time.Local)
	if err != nil {
		return validationError("ics", err.Error())
	}
	ctx := r.Context()
	apps, err := s.store.ListApplications(ctx, store.ApplicationFilter{Archived: "include"})
	if err != nil {
		return storeError(err, "Application")
	}
	byJob := map[int64]models.Application{}
	for _, a := range apps {
		byJob[a.JobID] = a
	}
	rows := make([]icsPreviewRow, 0, len(res.Events))
	seen := map[string]bool{}
	warnings := res.Warnings
	for i, ev := range res.Events {
		if seen[ev.UID] {
			warnings = append(warnings, fmt.Sprintf("skipped a second event with the same UID %q", ev.Summary))
			continue
		}
		seen[ev.UID] = true
		company, role := guessCompanyRole(ev)
		row := icsPreviewRow{Index: i, Event: ev, Kind: guessKind(ev), GuessCompany: company, GuessRole: role, Candidates: []icsMatch{}}
		for _, a := range matchApplications(apps, company) {
			row.Candidates = append(row.Candidates, toMatch(a))
		}
		if len(row.Candidates) > 0 {
			m := row.Candidates[0]
			row.Match = &m
		}
		if existing, err := s.store.FindEventByNoteMarker(ctx, icsMarker(ev.UID)); err == nil {
			row.AlreadyImported, row.ExistingEventID = true, existing.ID
			if existing.JobID != nil {
				if a, ok := byJob[*existing.JobID]; ok {
					m := toMatch(a)
					row.Match = &m
				}
			}
		}
		rows = append(rows, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events": rows, "warnings": warnings, "cap": ics.MaxEvents,
	})
	return nil
}

type icsDecision struct {
	UID           string `json:"uid"`
	Action        string `json:"action"` // match | create | skip
	ApplicationID int64  `json:"application_id"`
	Company       string `json:"company"`
	Title         string `json:"title"`
	Kind          string `json:"kind"`
}

// eventWindow turns a parsed event into RFC 3339 start and end the events table accepts.
func eventWindow(ev ics.Event) (start, end time.Time, err error) {
	if ev.AllDay {
		start, err = time.ParseInLocation("2006-01-02", ev.Start, time.Local)
		if err != nil {
			return
		}
		last := start
		if ev.End != "" {
			if l, e := time.ParseInLocation("2006-01-02", ev.End, time.Local); e == nil && l.After(start) {
				last = l
			}
		}
		end = last.AddDate(0, 0, 1)
	} else {
		start, err = time.Parse(time.RFC3339, ev.Start)
		if err != nil {
			return
		}
		end = start.Add(time.Hour)
		if ev.End != "" {
			if e, perr := time.Parse(time.RFC3339, ev.End); perr == nil && e.After(start) {
				end = e
			}
		}
	}
	if end.Sub(start) > 7*24*time.Hour {
		end = start.Add(7 * 24 * time.Hour)
	}
	return start.Local(), end.Local(), nil
}

func icsNotes(ev ics.Event) string {
	var parts []string
	if d := strings.TrimSpace(ev.Description); d != "" {
		if len(d) > 3000 {
			d = d[:3000]
		}
		parts = append(parts, d)
	}
	if ev.URL != "" && len(ev.URL) < 400 {
		parts = append(parts, ev.URL)
	}
	parts = append(parts, icsMarker(ev.UID))
	return strings.Join(parts, "\n\n")
}

// calendarImportApply handles POST /v1/calendar/import/apply: { ics, decisions: [...] }.
func (s *Server) calendarImportApply(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ICS       string        `json:"ics"`
		Decisions []icsDecision `json:"decisions"`
	}
	if err := decodeJSONLimit(w, r, &body, maxCalendarImportBody); err != nil {
		return err
	}
	res, err := ics.Parse(body.ICS, time.Local)
	if err != nil {
		return validationError("ics", err.Error())
	}
	if len(body.Decisions) == 0 || len(body.Decisions) > ics.MaxEvents {
		return validationError("decisions", "send one decision per event")
	}
	events := map[string]ics.Event{}
	for _, ev := range res.Events {
		events[ev.UID] = ev
	}
	ctx := r.Context()
	needsProfile := false
	for _, d := range body.Decisions {
		if d.Action == "create" {
			needsProfile = true
		}
	}
	if needsProfile {
		if _, err := s.store.GetProfile(ctx); err != nil {
			return &apiError{Status: http.StatusConflict, Code: "no_profile",
				Message: "Creating applications needs a master resume; add your name and skills on the Resume page first."}
		}
	}
	// Validate every decision before writing any, so a bad row never leaves a half import.
	for _, d := range body.Decisions {
		switch d.Action {
		case "skip":
		case "match":
			if _, err := s.store.GetApplication(ctx, d.ApplicationID); err != nil {
				return validationError("application_id", "that application no longer exists")
			}
		case "create":
			if strings.TrimSpace(d.Company) == "" || strings.TrimSpace(d.Title) == "" {
				return validationError("company", "a new application needs a company and a role")
			}
		default:
			return validationError("action", "action must be match, create or skip")
		}
		if d.Action != "skip" {
			if _, ok := events[d.UID]; !ok {
				return validationError("uid", "that event is not in the file")
			}
			if d.Kind != "" && !eventKinds[d.Kind] {
				return validationError("kind", "kind must be interview, call, follow_up or other")
			}
		}
	}

	out := map[string]int{"created_events": 0, "updated_events": 0, "removed_events": 0, "created_applications": 0, "skipped": 0}
	touched := []int64{}
	err = s.store.WithTx(ctx, func(tx *store.Store) error {
		for _, d := range body.Decisions {
			if d.Action == "skip" {
				out["skipped"]++
				continue
			}
			ev := events[d.UID]
			existing, findErr := tx.FindEventByNoteMarker(ctx, icsMarker(ev.UID))
			found := findErr == nil
			if ev.Cancelled && !found {
				out["skipped"]++
				continue
			}
			var app models.Application
			if d.Action == "match" {
				a, err := tx.GetApplication(ctx, d.ApplicationID)
				if err != nil {
					return err
				}
				app = a
			} else {
				job, err := tx.CreateJob(ctx, models.Job{Source: "manual", CompanyName: strings.TrimSpace(d.Company), PositionTitle: strings.TrimSpace(d.Title)})
				if err != nil {
					return err
				}
				a, err := tx.CreateApplication(ctx, models.Application{JobID: job.ID, Status: "Interviewing"})
				if err != nil {
					return err
				}
				app = a
				out["created_applications"]++
			}
			when := ev.Start
			if ev.Cancelled {
				if err := tx.DeleteEvent(ctx, existing.ID); err != nil {
					return err
				}
				out["removed_events"]++
				if err := tx.AddApplicationEvent(ctx, app.ID, "calendar", "Calendar invite cancelled: "+ev.Summary, ""); err != nil {
					return err
				}
				touched = append(touched, app.ID)
				continue
			}
			start, end, err := eventWindow(ev)
			if err != nil {
				return validationError("start", "that event's time could not be read")
			}
			kind := d.Kind
			if kind == "" {
				kind = guessKind(ev)
			}
			title := ev.Summary
			if len(title) > 200 {
				title = title[:200]
			}
			in := store.EventInput{JobID: &app.JobID, Kind: kind, Title: title, StartsAt: start.Format(time.RFC3339),
				EndsAt: end.Format(time.RFC3339), Location: truncate(ev.Location, 300), Notes: icsNotes(ev)}
			verb := "imported"
			if found {
				if _, err := tx.UpdateEvent(ctx, existing.ID, in); err != nil {
					return err
				}
				out["updated_events"]++
				verb = "updated"
			} else {
				if _, err := tx.CreateEvent(ctx, in); err != nil {
					return err
				}
				out["created_events"]++
			}
			if err := tx.AddApplicationEvent(ctx, app.ID, "calendar", fmt.Sprintf("Calendar invite %s: %s, %s", verb, title, when), ""); err != nil {
				return err
			}
			// The next step follows the invite when it is upcoming and sooner than what is set.
			day := start.Format("2006-01-02")
			if day >= time.Now().Format("2006-01-02") && (app.NextStepDate == nil || *app.NextStepDate == "" || *app.NextStepDate > day || *app.NextStepDate < time.Now().Format("2006-01-02")) {
				app.NextStepDate = &day
				if _, err := tx.UpdateApplication(ctx, app.ID, app); err != nil {
					return err
				}
			}
			touched = append(touched, app.ID)
		}
		return nil
	})
	if err != nil {
		if _, ok := err.(*apiError); ok {
			return err
		}
		return storeError(err, "Calendar event")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created_events": out["created_events"], "updated_events": out["updated_events"], "removed_events": out["removed_events"],
		"created_applications": out["created_applications"], "skipped": out["skipped"], "application_ids": touched,
	})
	return nil
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n]
	}
	return s
}
