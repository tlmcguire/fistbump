// Package ics parses the VEVENTs of an RFC 5545 calendar file (a calendar invite) into plain
// structs. It is deliberately small: it reads what an interview invite carries (summary, times,
// location, description, organizer, url, uid) and nothing else. Deterministic, no network.
package ics

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// MaxBytes caps the file size the parser reads.
	MaxBytes = 1 << 20
	// MaxEvents caps how many events one file may carry.
	MaxEvents = 200
)

// Event is one VEVENT.
type Event struct {
	UID            string `json:"uid"`
	Summary        string `json:"summary"`
	Start          string `json:"start"` // RFC 3339 for timed events, YYYY-MM-DD for all-day
	End            string `json:"end"`   // same form as Start; may be empty
	AllDay         bool   `json:"all_day"`
	Floating       bool   `json:"floating"` // no zone in the file; read in the computer's local zone
	Location       string `json:"location"`
	Description    string `json:"description"`
	URL            string `json:"url"`
	OrganizerName  string `json:"organizer_name"`
	OrganizerEmail string `json:"organizer_email"`
	Cancelled      bool   `json:"cancelled"`
}

// Result is a parsed file: its events and notes about what was skipped.
type Result struct {
	Events   []Event  `json:"events"`
	Warnings []string `json:"warnings,omitempty"`
}

type prop struct {
	name   string
	params map[string]string
	value  string
}

// Unfold joins folded lines (a CRLF or LF followed by one space or tab continues the line).
func Unfold(text string) []string {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
	}
	return lines
}

// Unescape reverses TEXT escaping: \n \N newline, \, \; \\ literal.
func Unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parseLine splits "NAME;P=V;P2=\"V,2\":value". Quotes may hold colons and semicolons.
func parseLine(line string) (prop, bool) {
	inQuote := false
	colon := -1
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuote = !inQuote
		case ':':
			if !inQuote {
				colon = i
			}
		}
		if colon >= 0 {
			break
		}
	}
	if colon <= 0 {
		return prop{}, false
	}
	head, value := line[:colon], line[colon+1:]
	var parts []string
	start := 0
	inQuote = false
	for i := 0; i < len(head); i++ {
		switch head[i] {
		case '"':
			inQuote = !inQuote
		case ';':
			if !inQuote {
				parts = append(parts, head[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, head[start:])
	p := prop{name: strings.ToUpper(strings.TrimSpace(parts[0])), params: map[string]string{}, value: value}
	for _, kv := range parts[1:] {
		if eq := strings.IndexByte(kv, '='); eq > 0 {
			p.params[strings.ToUpper(strings.TrimSpace(kv[:eq]))] = strings.Trim(kv[eq+1:], `"`)
		}
	}
	return p, true
}

// Parse reads the VEVENTs of text. Events with no usable start are skipped with a warning; an
// over-size file or one with too many events is an error. Local is the zone floating times use.
func Parse(text string, local *time.Location) (Result, error) {
	if len(text) > MaxBytes {
		return Result{}, fmt.Errorf("the calendar file is larger than %d KiB", MaxBytes>>10)
	}
	if local == nil {
		local = time.Local
	}
	if !strings.Contains(strings.ToUpper(text), "BEGIN:VCALENDAR") {
		return Result{}, errors.New("this does not look like a calendar (.ics) file")
	}
	var res Result
	var cur []prop
	in := false
	depth := 0
	count := 0
	for _, line := range Unfold(text) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		u := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case u == "BEGIN:VEVENT":
			in, cur, depth = true, nil, 0
			continue
		case u == "END:VEVENT":
			if !in {
				continue
			}
			in = false
			count++
			if count > MaxEvents {
				return Result{}, fmt.Errorf("the calendar file has more than %d events", MaxEvents)
			}
			ev, err := build(cur, local)
			if err != nil {
				res.Warnings = append(res.Warnings, err.Error())
				continue
			}
			res.Events = append(res.Events, ev)
			continue
		case in && strings.HasPrefix(u, "BEGIN:"):
			// A nested component (VALARM): its properties must not leak into the event.
			depth++
			continue
		case in && depth > 0 && strings.HasPrefix(u, "END:"):
			depth--
			continue
		}
		if !in || depth > 0 {
			continue
		}
		if p, ok := parseLine(line); ok {
			cur = append(cur, p)
		}
	}
	return res, nil
}

func build(props []prop, local *time.Location) (Event, error) {
	var ev Event
	var dtstart, dtend *prop
	for i := range props {
		p := props[i]
		switch p.name {
		case "UID":
			ev.UID = strings.TrimSpace(p.value)
		case "SUMMARY":
			ev.Summary = strings.TrimSpace(Unescape(p.value))
		case "LOCATION":
			ev.Location = strings.TrimSpace(Unescape(p.value))
		case "DESCRIPTION":
			ev.Description = strings.TrimSpace(Unescape(p.value))
		case "URL":
			ev.URL = strings.TrimSpace(p.value)
		case "STATUS":
			ev.Cancelled = strings.EqualFold(strings.TrimSpace(p.value), "CANCELLED")
		case "ORGANIZER":
			ev.OrganizerName = strings.TrimSpace(Unescape(p.params["CN"]))
			v := strings.TrimSpace(p.value)
			if len(v) > 7 && strings.EqualFold(v[:7], "mailto:") {
				v = v[7:]
			}
			if strings.Contains(v, "@") {
				ev.OrganizerEmail = strings.ToLower(v)
			}
		case "DTSTART":
			if dtstart == nil {
				dtstart = &props[i]
			}
		case "DTEND":
			if dtend == nil {
				dtend = &props[i]
			}
		}
	}
	if dtstart == nil {
		return Event{}, fmt.Errorf("skipped %q: no start time", ev.Summary)
	}
	start, allDay, floating, err := parseTime(*dtstart, local)
	if err != nil {
		return Event{}, fmt.Errorf("skipped %q: %v", ev.Summary, err)
	}
	ev.AllDay, ev.Floating = allDay, floating
	if allDay {
		ev.Start = start.Format("2006-01-02")
	} else {
		ev.Start = start.Format(time.RFC3339)
	}
	if dtend != nil {
		if end, _, _, err := parseTime(*dtend, local); err == nil && end.After(start) {
			if allDay {
				// DTEND of an all-day event is exclusive.
				ev.End = end.AddDate(0, 0, -1).Format("2006-01-02")
			} else {
				ev.End = end.Format(time.RFC3339)
			}
		}
	}
	if ev.UID == "" {
		ev.UID = "noid:" + strings.ToLower(ev.Summary) + "|" + ev.Start
	}
	if ev.Summary == "" {
		ev.Summary = "(no title)"
	}
	return ev, nil
}

func parseTime(p prop, local *time.Location) (t time.Time, allDay, floating bool, err error) {
	v := strings.TrimSpace(p.value)
	if strings.EqualFold(p.params["VALUE"], "DATE") || (len(v) == 8 && !strings.ContainsAny(v, "T")) {
		t, err = time.ParseInLocation("20060102", v, local)
		if err != nil {
			return t, false, false, fmt.Errorf("unreadable date %q", v)
		}
		return t, true, false, nil
	}
	if strings.HasSuffix(v, "Z") || strings.HasSuffix(v, "z") {
		t, err = time.Parse("20060102T150405Z", strings.ToUpper(v))
		if err != nil {
			return t, false, false, fmt.Errorf("unreadable time %q", v)
		}
		return t.In(local), false, false, nil
	}
	loc := local
	floating = true
	if tz := p.params["TZID"]; tz != "" {
		if l, lerr := time.LoadLocation(tz); lerr == nil {
			loc, floating = l, false
		}
		// An unknown TZID (Outlook's "Eastern Standard Time") reads as local, flagged floating.
	}
	t, err = time.ParseInLocation("20060102T150405", v, loc)
	if err != nil {
		t, err = time.ParseInLocation("20060102T1504", v, loc)
		if err != nil {
			return t, false, false, fmt.Errorf("unreadable time %q", v)
		}
	}
	return t, false, floating, nil
}
