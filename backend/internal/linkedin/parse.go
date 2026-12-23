package linkedin

import (
	"regexp"
	"strings"
)

// Kinds of file the importer understands.
const (
	KindApplications = "applications"
	KindPositions    = "positions"
	KindEducation    = "education"
	KindSkills       = "skills"
	KindProfile      = "profile"
	KindIgnored      = "ignored"
)

// Assumed column names, compared after lowercasing and dropping punctuation. First match wins.
var (
	colAppDate    = []string{"applicationdate", "dateapplied", "appliedon", "applieddate", "date"}
	colAppCompany = []string{"companyname", "company", "employer", "organization"}
	colAppTitle   = []string{"jobtitle", "title", "positiontitle", "position", "role"}
	colAppURL     = []string{"joburl", "joblink", "jobposting", "url", "link"}
	colAppResume  = []string{"resumename", "resume", "resumefile"}
	colAppQA      = []string{"questionandanswers", "questionsandanswers", "questionsanswers", "screeningquestions", "answers"}

	colPosCompany = []string{"companyname", "company", "employer", "organization"}
	colPosTitle   = []string{"title", "jobtitle", "positiontitle", "position", "role"}
	colPosStart   = []string{"startedon", "startdate", "start", "from", "datestarted"}
	colPosEnd     = []string{"finishedon", "enddate", "end", "to", "datefinished", "endedon"}
	colPosDesc    = []string{"description", "summary", "details"}
	colPosLoc     = []string{"location", "place"}

	colEduSchool   = []string{"schoolname", "school", "institution", "university"}
	colEduDegree   = []string{"degreename", "degree", "degreelevel"}
	colEduField    = []string{"fieldofstudy", "field", "major", "discipline"}
	colEduEnd      = []string{"enddate", "endedon", "graduationdate", "finishedon", "end"}
	colEduNotes    = []string{"notes", "note", "description"}
	colEduActivity = []string{"activities", "activitiesandsocieties"}

	colSkillName = []string{"name", "skill", "skillname", "skills"}
)

// FileInfo says how a file was read.
type FileInfo struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Rows int    `json:"rows"`
	Note string `json:"note,omitempty"`
}

// Application is one row of the job applications file.
type Application struct {
	Index       int
	Company     string
	Title       string
	DateApplied string // YYYY-MM-DD, or ""
	URL         string
	Notes       string
	Warnings    []string
	Skip        string // non-empty: why the row cannot be imported
}

// Position is one work history entry.
type Position struct {
	Index       int
	Company     string
	Title       string
	Start       string // YYYY-MM-DD or YYYY-MM, or ""
	End         string // "" with Current set when the role is ongoing
	Current     bool
	DateNA      bool
	Location    string
	Description string
	Warnings    []string
	Skip        string
}

// Education is one school entry.
type Education struct {
	Index    int
	School   string
	Degree   string
	Field    string
	End      string
	Details  string
	Warnings []string
	Skip     string
}

// Result is everything found in an export. Profile.csv is recognized but nothing from it is read:
// names, email, phone, address and headline never leave the file.
type Result struct {
	Files        []FileInfo
	Applications []Application
	Positions    []Position
	Education    []Education
	Skills       []string
	Warnings     []string
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phoneRe = regexp.MustCompile(`\+?\d[\d\s().\-]{7,}\d`)
)

// redact removes email addresses and phone numbers from free text. Screening answers often hold
// them, and contact details are never imported.
func redact(s string) string {
	s = emailRe.ReplaceAllString(s, "[removed]")
	return phoneRe.ReplaceAllString(s, "[removed]")
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && s[cut]&0xC0 == 0x80 { // do not split a UTF-8 sequence
		cut--
	}
	return strings.TrimSpace(s[:cut])
}

func nameKey(name string) string {
	k := normKey(strings.TrimSuffix(strings.ToLower(name), ".csv"))
	return k
}

// classify decides what a CSV holds: by file name first, then by its columns, so a renamed file
// still imports.
func classify(name string, t Table) string {
	switch nameKey(name) {
	case "jobapplications", "applications", "jobapplication":
		return KindApplications
	case "positions", "position", "experience", "workexperience":
		return KindPositions
	case "education", "schools":
		return KindEducation
	case "skills", "skill":
		return KindSkills
	case "profile":
		return KindProfile
	}
	switch {
	case t.Has(colAppCompany...) && t.Has(colAppTitle...) && t.Has(colAppDate...) && !t.Has(colPosStart...):
		return KindApplications
	case t.Has(colPosCompany...) && t.Has(colPosTitle...) && t.Has(colPosStart...):
		return KindPositions
	case t.Has(colEduSchool...):
		return KindEducation
	}
	return KindIgnored
}

// Parse reads every CSV it recognizes. Unknown files and missing columns become notes, never errors.
func Parse(files []File) Result {
	var res Result
	seenKind := map[string]bool{}
	for _, f := range files {
		t, err := ParseTable(f.Data)
		if err != nil {
			res.Files = append(res.Files, FileInfo{Name: f.Name, Kind: KindIgnored, Note: "could not be read as CSV"})
			continue
		}
		kind := classify(f.Name, t)
		info := FileInfo{Name: f.Name, Kind: kind, Rows: len(t.Rows)}
		if kind != KindIgnored && kind != KindProfile && seenKind[kind] {
			info.Kind, info.Note = KindIgnored, "another file of this kind was already read"
			res.Files = append(res.Files, info)
			continue
		}
		switch kind {
		case KindApplications:
			res.Applications = parseApplications(t, &info)
		case KindPositions:
			res.Positions = parsePositions(t, &info)
		case KindEducation:
			res.Education = parseEducation(t, &info)
		case KindSkills:
			res.Skills = parseSkills(t, &info)
		case KindProfile:
			info.Note = "recognized; nothing is read from it"
		default:
			info.Note = "not used"
		}
		if kind != KindIgnored && kind != KindProfile {
			seenKind[kind] = true
		}
		if len(t.Rows) > MaxRows {
			info.Note = strings.TrimSpace(info.Note + " only the first rows were read")
		}
		res.Files = append(res.Files, info)
	}
	return res
}

func rowsOf(t Table) [][]string {
	if len(t.Rows) > MaxRows {
		return t.Rows[:MaxRows]
	}
	return t.Rows
}

func parseApplications(t Table, info *FileInfo) []Application {
	if !t.Has(colAppCompany...) || !t.Has(colAppTitle...) {
		info.Note = "needs a company and a job title column"
	}
	var out []Application
	for i, rec := range rowsOf(t) {
		a := Application{
			Index:   i + 1,
			Company: clip(t.Get(rec, colAppCompany...), 500),
			Title:   clip(t.Get(rec, colAppTitle...), 500),
			URL:     t.Get(rec, colAppURL...),
		}
		if a.Company == "" || a.Title == "" {
			a.Skip = "no company or job title"
		}
		if d := t.Get(rec, colAppDate...); d != "" {
			if iso, ok := ParseDate(d); ok {
				a.DateApplied = fullDate(iso)
			} else {
				a.Warnings = append(a.Warnings, "application date not understood; imported without a date")
			}
		} else {
			a.Warnings = append(a.Warnings, "no application date")
		}
		if !strings.HasPrefix(strings.ToLower(a.URL), "http://") && !strings.HasPrefix(strings.ToLower(a.URL), "https://") {
			a.URL = ""
		}
		a.Notes = applicationNotes(t.Get(rec, colAppResume...), t.Get(rec, colAppQA...))
		out = append(out, a)
	}
	return out
}

// applicationNotes keeps the resume name and the screening answers, with contact details removed.
// The contact email and phone columns are never read.
func applicationNotes(resume, qa string) string {
	var parts []string
	parts = append(parts, "Imported from LinkedIn.")
	if resume != "" {
		parts = append(parts, "Resume: "+clip(redact(resume), 200)+".")
	}
	if qa != "" {
		parts = append(parts, "Screening answers: "+clip(redact(qa), 1500))
	}
	return strings.Join(parts, " ")
}

func parsePositions(t Table, info *FileInfo) []Position {
	if !t.Has(colPosCompany...) || !t.Has(colPosTitle...) {
		info.Note = "needs a company and a title column"
	}
	var out []Position
	for i, rec := range rowsOf(t) {
		p := Position{
			Index:       i + 1,
			Company:     clip(t.Get(rec, colPosCompany...), 500),
			Title:       clip(t.Get(rec, colPosTitle...), 500),
			Location:    clip(t.Get(rec, colPosLoc...), 500),
			Description: clip(t.Get(rec, colPosDesc...), 20000),
		}
		if p.Company == "" || p.Title == "" {
			p.Skip = "no company or title"
		}
		start, end := t.Get(rec, colPosStart...), t.Get(rec, colPosEnd...)
		if start != "" {
			if iso, ok := ParseDate(start); ok {
				p.Start = fullDate(iso)
			} else {
				p.Warnings = append(p.Warnings, "start date not understood")
			}
		}
		if end != "" {
			if iso, ok := ParseDate(end); ok {
				p.End = fullDate(iso)
			} else {
				p.Warnings = append(p.Warnings, "end date not understood")
			}
		}
		if p.Start != "" && p.End != "" && p.End < p.Start {
			p.Warnings = append(p.Warnings, "end date is before the start date; the end date was dropped")
			p.End = ""
		}
		switch {
		case p.Start == "" && p.End == "":
			p.DateNA = true
		case p.End == "" && end == "":
			p.Current = true
		}
		out = append(out, p)
	}
	return out
}

func parseEducation(t Table, info *FileInfo) []Education {
	if !t.Has(colEduSchool...) {
		info.Note = "needs a school name column"
	}
	var out []Education
	for i, rec := range rowsOf(t) {
		e := Education{
			Index:  i + 1,
			School: clip(t.Get(rec, colEduSchool...), 500),
			Degree: clip(t.Get(rec, colEduDegree...), 500),
			Field:  clip(t.Get(rec, colEduField...), 500),
		}
		if e.School == "" {
			e.Skip = "no school name"
		}
		// A combined "Bachelor of Science, Computer Science" splits at its first comma.
		if e.Field == "" {
			if a, b, ok := strings.Cut(e.Degree, ","); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(b) != "" {
				e.Degree, e.Field = strings.TrimSpace(a), strings.TrimSpace(b)
			}
		}
		if d := t.Get(rec, colEduEnd...); d != "" {
			if iso, ok := ParseDate(d); ok {
				e.End = fullDate(iso)
			} else {
				e.Warnings = append(e.Warnings, "end date not understood")
			}
		}
		var details []string
		if n := t.Get(rec, colEduNotes...); n != "" {
			details = append(details, n)
		}
		if a := t.Get(rec, colEduActivity...); a != "" {
			details = append(details, "Activities: "+a)
		}
		e.Details = clip(strings.Join(details, "\n"), 20000)
		out = append(out, e)
	}
	return out
}

func parseSkills(t Table, info *FileInfo) []string {
	if !t.Has(colSkillName...) {
		info.Note = "needs a Name column"
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, rec := range rowsOf(t) {
		s := clip(t.Get(rec, colSkillName...), 500)
		k := strings.ToLower(s)
		if s == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}
