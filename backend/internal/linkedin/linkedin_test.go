package linkedin

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
)

// Every fixture here is invented. None of it comes from a real export.

func buildZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseDate(t *testing.T) {
	cases := map[string]string{
		"Jan 2022":            "2022-01",
		"January 2022":        "2022-01",
		"2022-01-05":          "2022-01-05",
		"01/05/2022":          "2022-01-05",
		"25/01/2022":          "2022-01-25",
		"1/5/22":              "2022-01-05",
		"2022":                "2022",
		"2022-03":             "2022-03",
		"03/2022":             "2022-03",
		"Mar 4, 2021":         "2021-03-04",
		"4 Mar 2021":          "2021-03-04",
		"2022-01-05 10:30:00": "2022-01-05",
		"  Jan   2022 ":       "2022-01",
	}
	for in, want := range cases {
		got, ok := ParseDate(in)
		if !ok || got != want {
			t.Errorf("ParseDate(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "soon", "13/45/2022", "02/30/2022", "0000", "Present", "1850-01-01"} {
		if got, ok := ParseDate(bad); ok {
			t.Errorf("ParseDate(%q) = %q, want failure", bad, got)
		}
	}
}

func TestParseTableQuirks(t *testing.T) {
	// BOM, CRLF, a quoted comma, a doubled quote, a quoted newline, a short row and a blank row.
	csv := "\xef\xbb\xbfCompany Name,Job Title,Note\r\n\"Acme, Inc.\",\"Senior \"\"Dev\"\"\",\"line1\nline2\"\r\n\r\nBeta,Analyst\r\n"
	tb, err := ParseTable([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(tb.Rows))
	}
	if got := tb.Get(tb.Rows[0], "companyname"); got != "Acme, Inc." {
		t.Errorf("company = %q", got)
	}
	if got := tb.Get(tb.Rows[0], "jobtitle"); got != `Senior "Dev"` {
		t.Errorf("title = %q", got)
	}
	if got := tb.Get(tb.Rows[0], "note"); got != "line1\nline2" {
		t.Errorf("note = %q", got)
	}
	if got := tb.Get(tb.Rows[1], "note"); got != "" { // short row is padded, not a crash
		t.Errorf("short row note = %q", got)
	}
}

func TestParseTableUTF16AndPreamble(t *testing.T) {
	text := "Notes:\nSome explanation line\n\nFirst Name,Last Name,Headline\nA,B,C\n"
	units := utf16.Encode([]rune(text))
	data := []byte{0xFF, 0xFE}
	for _, u := range units {
		data = binary.LittleEndian.AppendUint16(data, u)
	}
	tb, err := ParseTable(data)
	if err != nil {
		t.Fatal(err)
	}
	if !tb.Has("firstname") || len(tb.Rows) != 1 {
		t.Fatalf("header %v rows %v", tb.Header, tb.Rows)
	}
}

func TestParseTableGarbage(t *testing.T) {
	for _, in := range []string{"", "\n\n", "\xff\xfe\xfa", "a,b\n\"unterminated,1\n"} {
		if _, err := ParseTable([]byte(in)); err != nil {
			continue // an error is fine; a panic is not
		}
	}
}

func TestApplications(t *testing.T) {
	csv := "Application Date,Contact Email,Contact Phone Number,Company Name,Job Title,Job Url,Resume Name,Question And Answers\n" +
		"01/05/2022,a@example.com,555-123-4567,Acme,Engineer,https://example.com/jobs/1,Resume v2.pdf,\"Email me at me@example.com or 555 123 4567. Years of Go: 5\"\n" +
		"2022-02-10,,,Beta,Analyst,javascript:alert(1),,\n" +
		"not a date,,,Gamma,Designer,,,\n" +
		",,,,,,,\n" +
		"2022-03-01,,,,Orphan title,,,\n"
	res := Parse([]File{{Name: "Job Applications.csv", Data: []byte(csv)}})
	if len(res.Applications) != 4 { // the fully blank row is dropped by the table reader
		t.Fatalf("applications = %d: %+v", len(res.Applications), res.Applications)
	}
	a := res.Applications[0]
	if a.Company != "Acme" || a.DateApplied != "2022-01-05" || a.URL != "https://example.com/jobs/1" {
		t.Errorf("first row: %+v", a)
	}
	for _, leak := range []string{"a@example.com", "me@example.com", "555-123-4567", "555 123 4567"} {
		if strings.Contains(a.Notes, leak) {
			t.Errorf("notes leak %q: %s", leak, a.Notes)
		}
	}
	if !strings.Contains(a.Notes, "Resume v2.pdf") || !strings.Contains(a.Notes, "Years of Go: 5") {
		t.Errorf("notes lost content: %s", a.Notes)
	}
	if res.Applications[1].URL != "" {
		t.Errorf("a non-http URL was kept: %q", res.Applications[1].URL)
	}
	if res.Applications[2].DateApplied != "" || len(res.Applications[2].Warnings) == 0 {
		t.Errorf("bad date: %+v", res.Applications[2])
	}
	if res.Applications[3].Skip == "" {
		t.Errorf("row without company was not skipped")
	}
}

func TestPositionsEducationSkills(t *testing.T) {
	pos := "Company Name,Title,Description,Location,Started On,Finished On\n" +
		"Acme,Engineer,Built things,Remote,Jan 2020,Mar 2022\n" +
		"Beta,Lead,,\"Austin, TX\",2022-04-01,\n" +
		"Gamma,Intern,,,,\n" +
		"Delta,Backwards,,,Jun 2021,Jan 2020\n"
	edu := "School Name,Start Date,End Date,Notes,Degree Name,Activities\n" +
		"State U,2012,2016,Dean's list,\"Bachelor of Science, Computer Science\",Chess club\n" +
		"Lake College,,,,,\n"
	skills := "Name\nGo\ngo\n\nSQL\n"
	profile := "First Name,Last Name,Headline,Summary\nInvented,Person,Dev,Hi\n"
	res := Parse([]File{
		{Name: "Positions.csv", Data: []byte(pos)},
		{Name: "Education.csv", Data: []byte(edu)},
		{Name: "Skills.csv", Data: []byte(skills)},
		{Name: "Profile.csv", Data: []byte(profile)},
		{Name: "Connections.csv", Data: []byte("x\n")},
	})
	if len(res.Positions) != 4 {
		t.Fatalf("positions: %+v", res.Positions)
	}
	if p := res.Positions[0]; p.Start != "2020-01-01" || p.End != "2022-03-01" || p.Current {
		t.Errorf("p0 %+v", p)
	}
	if p := res.Positions[1]; !p.Current || p.End != "" || p.Location != "Austin, TX" {
		t.Errorf("p1 %+v", p)
	}
	if p := res.Positions[2]; !p.DateNA {
		t.Errorf("p2 %+v", p)
	}
	if p := res.Positions[3]; p.End != "" || len(p.Warnings) == 0 {
		t.Errorf("p3 %+v", p)
	}
	if len(res.Education) != 2 || res.Education[0].Degree != "Bachelor of Science" || res.Education[0].Field != "Computer Science" ||
		res.Education[0].End != "2016-01-01" || !strings.Contains(res.Education[0].Details, "Chess club") {
		t.Errorf("education: %+v", res.Education)
	}
	if fmt.Sprint(res.Skills) != "[Go SQL]" {
		t.Errorf("skills: %v", res.Skills)
	}
	kinds := map[string]string{}
	for _, f := range res.Files {
		kinds[f.Name] = f.Kind
	}
	if kinds["Profile.csv"] != KindProfile || kinds["Connections.csv"] != KindIgnored {
		t.Errorf("kinds: %v", kinds)
	}
}

func TestRenamedFilesAndColumns(t *testing.T) {
	// File names are wrong; columns decide. Column names are the alternates.
	apps := "Date Applied,Company,Position,URL\n2023-05-01,Acme,Dev,https://example.com/x\n"
	pos := "Employer,Role,Start Date,End Date\nAcme,Dev,2019,2021\n"
	res := Parse([]File{{Name: "export1.csv", Data: []byte(apps)}, {Name: "export2.csv", Data: []byte(pos)}})
	if len(res.Applications) != 1 || len(res.Positions) != 1 {
		t.Fatalf("%+v", res)
	}
	if res.Positions[0].Start != "2019-01-01" {
		t.Errorf("year-only start: %q", res.Positions[0].Start)
	}
}

func TestMissingColumnsNeverCrash(t *testing.T) {
	res := Parse([]File{
		{Name: "Job Applications.csv", Data: []byte("Foo,Bar\n1,2\n")},
		{Name: "Positions.csv", Data: []byte("Zed\nx\n")},
		{Name: "Education.csv", Data: []byte("Zed\nx\n")},
		{Name: "Skills.csv", Data: []byte("Zed\nx\n")},
		{Name: "Empty.csv", Data: nil},
	})
	if len(res.Skills) != 0 {
		t.Errorf("skills %v", res.Skills)
	}
	for _, a := range res.Applications {
		if a.Skip == "" {
			t.Errorf("row imported with no company: %+v", a)
		}
	}
}

func TestReadZipOK(t *testing.T) {
	z := buildZip(t, map[string]string{
		"Positions.csv":            "Company Name,Title\nA,B\n",
		"nested/dir/Skills.csv":    "Name\nGo\n",
		"readme.txt":               "ignored",
		"__MACOSX/._Positions.csv": "junk",
	})
	files, warn, err := ReadZip(z)
	if err != nil || len(files) != 2 {
		t.Fatalf("files=%v warn=%v err=%v", files, warn, err)
	}
}

func TestReadZipHostile(t *testing.T) {
	if _, _, err := ReadZip([]byte("not a zip")); !errors.Is(err, ErrNotZip) {
		t.Errorf("garbage: %v", err)
	}
	if _, _, err := ReadZip(buildZip(t, map[string]string{"../../etc/evil.csv": "a,b\n"})); !errors.Is(err, ErrUnsafe) {
		t.Errorf("traversal: %v", err)
	}
	if _, _, err := ReadZip(buildZip(t, map[string]string{"/abs/Skills.csv": "a,b\n"})); !errors.Is(err, ErrUnsafe) {
		t.Errorf("absolute: %v", err)
	}
	if _, _, err := ReadZip(buildZip(t, map[string]string{`a\..\b.csv`: "a,b\n"})); !errors.Is(err, ErrUnsafe) {
		t.Errorf("backslash: %v", err)
	}
	if _, _, err := ReadZip(buildZip(t, map[string]string{"notes.txt": "x"})); !errors.Is(err, ErrNoCSV) {
		t.Errorf("no csv: %v", err)
	}
	// One entry over the per-entry cap, highly compressible, so the archive itself is tiny.
	big := strings.Repeat("a,b\n", MaxEntryBytes/4+10)
	z := buildZip(t, map[string]string{"Skills.csv": big})
	if len(z) > 1<<20 {
		t.Fatalf("fixture is not small: %d", len(z))
	}
	if _, _, err := ReadZip(z); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize entry: %v", err)
	}
	// Too many entries.
	many := map[string]string{}
	for i := 0; i <= MaxEntries; i++ {
		many[fmt.Sprintf("f%d.txt", i)] = "x"
	}
	if _, _, err := ReadZip(buildZip(t, many)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("many entries: %v", err)
	}
	// Archive over the upload cap.
	if _, _, err := ReadZip(append([]byte("PK\x03\x04"), make([]byte, MaxArchiveBytes)...)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge archive: %v", err)
	}
}

// A zip whose central directory declares a small size but whose data inflates past it must be
// refused: the declared size cannot be trusted.
func TestReadZipLyingSize(t *testing.T) {
	data := buildZip(t, map[string]string{"Skills.csv": strings.Repeat("Name\n", 5000)})
	// Patch the declared uncompressed size in the central directory (offset 24 from its signature).
	i := bytes.Index(data, []byte("PK\x01\x02"))
	if i < 0 {
		t.Fatal("no central directory")
	}
	binary.LittleEndian.PutUint32(data[i+24:], 100)
	if _, _, err := ReadZip(data); err == nil {
		t.Error("a zip that under-declares its size was accepted")
	}
}
