package ics

import (
	"strings"
	"testing"
	"time"
)

func nyc(t *testing.T) *time.Location {
	t.Helper()
	l, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata")
	}
	return l
}

const wrap = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n%s\r\nEND:VCALENDAR\r\n"

func cal(body string) string { return strings.Replace(wrap, "%s", body, 1) }

func TestParseFullEvent(t *testing.T) {
	text := cal("BEGIN:VEVENT\r\nUID:abc-1@example.com\r\nSUMMARY:Interview with Acme\\, Inc. \\; round 2\r\n" +
		"DTSTART:20270105T150000Z\r\nDTEND:20270105T160000Z\r\nLOCATION:Zoom\r\n" +
		"DESCRIPTION:Line one\\nLine two with a very long tail that is\r\n  folded over two lines\r\n" +
		"ORGANIZER;CN=\"Pat Lee\":mailto:Pat@Acme.com\r\nURL:https://acme.com/jobs/1\r\n" +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:Reminder\r\nEND:VALARM\r\nEND:VEVENT")
	res, err := Parse(text, time.UTC)
	if err != nil || len(res.Events) != 1 {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	e := res.Events[0]
	if e.UID != "abc-1@example.com" || e.Summary != "Interview with Acme, Inc. ; round 2" {
		t.Fatalf("summary/uid: %+v", e)
	}
	if e.Start != "2027-01-05T15:00:00Z" || e.End != "2027-01-05T16:00:00Z" || e.AllDay || e.Floating {
		t.Fatalf("times: %+v", e)
	}
	if e.Description != "Line one\nLine two with a very long tail that is folded over two lines" {
		t.Fatalf("description (folding/alarm leak): %q", e.Description)
	}
	if e.OrganizerName != "Pat Lee" || e.OrganizerEmail != "pat@acme.com" || e.URL != "https://acme.com/jobs/1" {
		t.Fatalf("organizer/url: %+v", e)
	}
}

func TestParseTimeForms(t *testing.T) {
	ny := nyc(t)
	text := cal("BEGIN:VEVENT\r\nUID:a\r\nSUMMARY:All day\r\nDTSTART;VALUE=DATE:20270110\r\nDTEND;VALUE=DATE:20270111\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:b\r\nSUMMARY:Floating\r\nDTSTART:20270110T090000\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:c\r\nSUMMARY:Zoned\r\nDTSTART;TZID=America/New_York:20270110T090000\r\nDTEND;TZID=America/New_York:20270110T100000\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:d\r\nSUMMARY:Outlook zone\r\nDTSTART;TZID=\"Eastern Standard Time\":20270110T090000\r\nEND:VEVENT")
	res, err := Parse(text, ny)
	if err != nil || len(res.Events) != 4 {
		t.Fatalf("err=%v events=%d", err, len(res.Events))
	}
	a, b, c, d := res.Events[0], res.Events[1], res.Events[2], res.Events[3]
	if !a.AllDay || a.Start != "2027-01-10" || a.End != "" && a.End != "2027-01-10" {
		t.Fatalf("all-day: %+v", a)
	}
	if !b.Floating || b.Start != "2027-01-10T09:00:00-05:00" {
		t.Fatalf("floating: %+v", b)
	}
	if c.Floating || c.Start != "2027-01-10T09:00:00-05:00" || c.End != "2027-01-10T10:00:00-05:00" {
		t.Fatalf("tzid: %+v", c)
	}
	if !d.Floating {
		t.Fatalf("unknown TZID should read as floating: %+v", d)
	}
}

func TestParseUTCConvertsToLocal(t *testing.T) {
	ny := nyc(t)
	res, err := Parse(cal("BEGIN:VEVENT\r\nUID:x\r\nSUMMARY:S\r\nDTSTART:20270105T150000Z\r\nEND:VEVENT"), ny)
	if err != nil || res.Events[0].Start != "2027-01-05T10:00:00-05:00" {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestParseLFOnlyAndCancelled(t *testing.T) {
	text := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:q\nSTATUS:CANCELLED\nSUMMARY:Gone\nDTSTART:20270105T150000Z\nEND:VEVENT\nEND:VCALENDAR\n"
	res, err := Parse(text, time.UTC)
	if err != nil || len(res.Events) != 1 || !res.Events[0].Cancelled {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestParseMalformed(t *testing.T) {
	if _, err := Parse("hello world", time.UTC); err == nil {
		t.Fatal("non-calendar text should error")
	}
	if _, err := Parse("", time.UTC); err == nil {
		t.Fatal("empty should error")
	}
	// Missing start, bad date, truncated file (no END:VEVENT) all skip without panicking.
	text := cal("BEGIN:VEVENT\r\nUID:1\r\nSUMMARY:No start\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:2\r\nSUMMARY:Bad\r\nDTSTART:2027-99-99\r\nEND:VEVENT\r\n" +
		"garbage line without colon\r\n" +
		"BEGIN:VEVENT\r\nUID:3\r\nSUMMARY:Truncated\r\nDTSTART:20270105T150000Z")
	res, err := Parse(text, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Events) != 0 || len(res.Warnings) != 2 {
		t.Fatalf("events=%d warnings=%v", len(res.Events), res.Warnings)
	}
	// END:VEVENT without BEGIN is ignored.
	if _, err := Parse(cal("END:VEVENT"), time.UTC); err != nil {
		t.Fatal(err)
	}
}

func TestParseCaps(t *testing.T) {
	if _, err := Parse("BEGIN:VCALENDAR\r\n"+strings.Repeat("X", MaxBytes), time.UTC); err == nil {
		t.Fatal("oversize file should error")
	}
	var b strings.Builder
	for i := 0; i <= MaxEvents; i++ {
		b.WriteString("BEGIN:VEVENT\r\nSUMMARY:e\r\nDTSTART:20270105T150000Z\r\nEND:VEVENT\r\n")
	}
	if _, err := Parse(cal(b.String()), time.UTC); err == nil {
		t.Fatal("too many events should error")
	}
}

func TestMissingUIDGetsStableKey(t *testing.T) {
	text := cal("BEGIN:VEVENT\r\nSUMMARY:Chat\r\nDTSTART:20270105T150000Z\r\nEND:VEVENT")
	a, _ := Parse(text, time.UTC)
	b, _ := Parse(text, time.UTC)
	if a.Events[0].UID == "" || a.Events[0].UID != b.Events[0].UID {
		t.Fatalf("uid not stable: %q %q", a.Events[0].UID, b.Events[0].UID)
	}
}

func TestUnescape(t *testing.T) {
	if got := Unescape(`a\,b\;c\\d\Ne\n`); got != "a,b;c\\d\ne\n" {
		t.Fatalf("%q", got)
	}
	if got := Unescape(`trailing\`); got != `trailing\` {
		t.Fatalf("%q", got)
	}
}
