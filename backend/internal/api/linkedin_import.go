package api

// Item 91: import the person's own LinkedIn data export. POST /v1/import/linkedin/preview parses
// the zip (or loose CSVs) in memory and reports what would be added; POST /v1/import/linkedin/apply
// parses it again and writes only the sections the person ticked. The server keeps nothing between
// the two calls, so a preview can never be applied to a different file, and nothing is written
// before the apply call. Imports only add: an entry that matches one already saved is skipped and
// no existing row is changed.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/linkedin"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

const (
	maxLinkedInBody  = (linkedin.MaxArchiveBytes+2)/3*4 + 256<<10
	maxLinkedInFiles = 30
	maxLinkedInItems = 300 // rows listed per section in a preview; the counts are always exact
)

var linkedInSections = []string{"applications", "positions", "education", "skills"}

type linkedInFileBody struct {
	Name       string `json:"name"`
	DataBase64 string `json:"data_base64"`
}

type linkedInBody struct {
	Filename   string             `json:"filename"`
	DataBase64 string             `json:"data_base64"`
	Files      []linkedInFileBody `json:"files"`
	Sections   []string           `json:"sections"`
}

type linkedInItem struct {
	Index  int    `json:"index"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	State  string `json:"state"` // new, duplicate, skipped
	Reason string `json:"reason,omitempty"`
}

type linkedInSection struct {
	Found     int            `json:"found"`
	New       int            `json:"new"`
	Duplicate int            `json:"duplicate"`
	Skipped   int            `json:"skipped"`
	Items     []linkedInItem `json:"items"`
	Truncated bool           `json:"truncated,omitempty"`
}

func (sec *linkedInSection) add(it linkedInItem) {
	sec.Found++
	switch it.State {
	case "new":
		sec.New++
	case "duplicate":
		sec.Duplicate++
	default:
		sec.Skipped++
	}
	if len(sec.Items) < maxLinkedInItems {
		sec.Items = append(sec.Items, it)
	} else {
		sec.Truncated = true
	}
}

// linkedInPlan is what a parse comes to against the saved data: the preview shows it and the apply
// writes the rows in it.
type linkedInPlan struct {
	Files    []linkedin.FileInfo
	Warnings []string
	Sections map[string]*linkedInSection

	apps       []linkedin.Application
	exps       []models.Experience
	edus       []models.Education
	skills     []string
	skillsOver int
	hasProfile bool
}

func linkedInLoad(b linkedInBody) (linkedin.Result, []string, error) {
	var files []linkedin.File
	var warnings []string
	add := func(name, data string) error {
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil || len(raw) == 0 {
			return validationError("data_base64", "The file is empty or could not be read.")
		}
		if linkedin.IsZip(raw) {
			got, warn, err := linkedin.ReadZip(raw)
			if err != nil {
				return validationError("data_base64", linkedInMessage(err))
			}
			files = append(files, got...)
			warnings = append(warnings, warn...)
			return nil
		}
		if len(raw) > linkedin.MaxEntryBytes {
			return validationError("data_base64", "That file is too large to import.")
		}
		if strings.TrimSpace(name) == "" {
			name = "upload.csv"
		}
		files = append(files, linkedin.File{Name: name, Data: raw})
		return nil
	}
	switch {
	case b.DataBase64 != "" && len(b.Files) > 0:
		return linkedin.Result{}, nil, validationError("files", "give data_base64 or files, not both")
	case b.DataBase64 != "":
		if err := add(b.Filename, b.DataBase64); err != nil {
			return linkedin.Result{}, nil, err
		}
	case len(b.Files) > 0:
		if len(b.Files) > maxLinkedInFiles {
			return linkedin.Result{}, nil, validationError("files", fmt.Sprintf("at most %d files at once", maxLinkedInFiles))
		}
		for _, f := range b.Files {
			if err := add(f.Name, f.DataBase64); err != nil {
				return linkedin.Result{}, nil, err
			}
		}
	default:
		return linkedin.Result{}, nil, validationError("data_base64", "data_base64 or files is required")
	}
	res := linkedin.Parse(files)
	return res, warnings, nil
}

func linkedInMessage(err error) string {
	switch {
	case errors.Is(err, linkedin.ErrNotZip):
		return "That file is not a zip archive or CSV."
	case errors.Is(err, linkedin.ErrUnsafe):
		return "The archive has a file path that is not safe to read, so it was not opened."
	case errors.Is(err, linkedin.ErrZipBomb):
		return "The archive is larger inside than it says, so it was not opened."
	case errors.Is(err, linkedin.ErrNoCSV):
		return "The archive has no CSV files. Request your data from LinkedIn and choose the full archive."
	case errors.Is(err, linkedin.ErrTooLarge):
		return "The archive is too large to import: " + err.Error() + "."
	}
	return "The archive could not be read."
}

func liWords(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return b.String()
}

func liMonth(d *string) string {
	if d == nil || len(*d) < 7 {
		return ""
	}
	return (*d)[:7]
}

func buildLinkedInPlan(ctx context.Context, st *store.Store, res linkedin.Result, warnings []string) (*linkedInPlan, error) {
	plan := &linkedInPlan{Files: res.Files, Warnings: append(warnings, res.Warnings...), Sections: map[string]*linkedInSection{}}
	for _, name := range linkedInSections {
		plan.Sections[name] = &linkedInSection{Items: []linkedInItem{}}
	}
	if plan.Files == nil {
		plan.Files = []linkedin.FileInfo{}
	}
	master, err := st.GetMaster(ctx)
	if err != nil {
		return nil, storeError(err, "Resume")
	}
	plan.hasProfile = master.Profile != nil

	// Applications: a row repeats an existing job when the listing URL matches, or the company and
	// normalized title match. Inside the file, a repeat of the same company, title and date counts.
	ids, err := st.JobIdentities(ctx)
	if err != nil {
		return nil, storeError(err, "Application")
	}
	urlSeen, ctSeen, fileSeen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, it := range ids {
		if u := importURLKey(it.ListingURL); u != "" {
			urlSeen[u] = true
		}
		ctSeen[liWords(it.CompanyName)+"|"+liWords(it.PositionTitle)] = true
	}
	for _, a := range res.Applications {
		item := linkedInItem{Index: a.Index, Label: strings.TrimSpace(a.Title + " at " + a.Company), Detail: a.DateApplied, State: "new"}
		switch {
		case a.Skip != "":
			item.Label, item.State, item.Reason = fmt.Sprintf("Row %d", a.Index), "skipped", a.Skip
		case urlSeen[importURLKey(a.URL)] && a.URL != "":
			item.State, item.Reason = "duplicate", "a saved job has the same listing URL"
		case ctSeen[liWords(a.Company)+"|"+liWords(a.Title)]:
			item.State, item.Reason = "duplicate", "a saved job has the same company and title"
		case fileSeen[liWords(a.Company)+"|"+liWords(a.Title)+"|"+a.DateApplied]:
			item.State, item.Reason = "duplicate", "repeats an earlier row in the file"
		}
		if item.State == "new" {
			fileSeen[liWords(a.Company)+"|"+liWords(a.Title)+"|"+a.DateApplied] = true
			if a.URL != "" {
				urlSeen[importURLKey(a.URL)] = true
			}
			plan.apps = append(plan.apps, a)
		}
		plan.Sections["applications"].add(item)
	}

	// Positions: the same company and title with the same start month (or either start missing).
	type held struct{ company, title, start string }
	var have []held
	for _, e := range master.Experiences {
		have = append(have, held{liWords(e.CompanyName), liWords(e.JobTitle), liMonth(e.StartDate)})
	}
	for _, p := range res.Positions {
		item := linkedInItem{Index: p.Index, Label: strings.TrimSpace(p.Title + " at " + p.Company), State: "new"}
		switch {
		case p.DateNA:
		case p.Current:
			item.Detail = p.Start + " to present"
		case p.End != "":
			item.Detail = p.Start + " to " + p.End
		default:
			item.Detail = p.Start
		}
		var exp models.Experience
		if p.Skip != "" {
			item.Label, item.State, item.Reason = fmt.Sprintf("Row %d", p.Index), "skipped", p.Skip
		} else {
			body := experienceBody{CompanyName: p.Company, JobTitle: p.Title, DateNA: p.DateNA,
				StartDate: nilIfEmpty(p.Start), EndDate: nilIfEmpty(p.End), Location: nilIfEmpty(p.Location),
				Description: nilIfEmpty(p.Description)}
			var verr error
			if exp, verr = body.validate(); verr != nil {
				item.State, item.Reason = "skipped", "not a valid entry: "+verr.Error()
			}
		}
		if item.State == "new" {
			h := held{liWords(p.Company), liWords(p.Title), liMonth(exp.StartDate)}
			if slices.ContainsFunc(have, func(o held) bool {
				return o.company == h.company && o.title == h.title && (o.start == h.start || o.start == "" || h.start == "")
			}) {
				item.State, item.Reason = "duplicate", "the master resume already has this role"
			} else {
				have = append(have, h)
				plan.exps = append(plan.exps, exp)
			}
		}
		plan.Sections["positions"].add(item)
	}

	// Education: the same school and degree, by the resume's own matching rules.
	existing := models.UniqueEducation(master.Education)
	for _, e := range res.Education {
		item := linkedInItem{Index: e.Index, Label: strings.TrimSpace(e.Degree + " " + e.School), Detail: e.End, State: "new"}
		if e.Degree == "" {
			item.Label = e.School
		} else {
			item.Label = e.Degree + ", " + e.School
		}
		var edu models.Education
		if e.Skip != "" {
			item.Label, item.State, item.Reason = fmt.Sprintf("Row %d", e.Index), "skipped", e.Skip
		} else {
			body := educationBody{Institution: e.School, DegreeLevel: nilIfEmpty(e.Degree), Discipline: nilIfEmpty(e.Field),
				GraduationDate: nilIfEmpty(e.End), Details: nilIfEmpty(e.Details)}
			var verr error
			if edu, verr = body.validate(); verr != nil {
				item.State, item.Reason = "skipped", "not a valid entry: "+verr.Error()
			}
		}
		if item.State == "new" {
			if slices.ContainsFunc(existing, func(o models.Education) bool { return models.SameEducationDegree(o, edu) }) {
				item.State, item.Reason = "duplicate", "the master resume already has this degree"
			} else {
				existing = append(existing, edu)
				plan.edus = append(plan.edus, edu)
			}
		}
		plan.Sections["education"].add(item)
	}

	// Skills: matched case-insensitively against the profile's and every role's skills. The list is
	// capped, so past the cap a skill is reported as skipped.
	haveSkills := map[string]bool{}
	for _, sk := range master.Skills() {
		haveSkills[strings.ToLower(strings.TrimSpace(sk))] = true
	}
	room := maxListItems
	if master.Profile != nil {
		room -= len(master.Profile.Skills)
	}
	for i, sk := range res.Skills {
		item := linkedInItem{Index: i + 1, Label: sk, State: "new"}
		switch {
		case haveSkills[strings.ToLower(sk)]:
			item.State, item.Reason = "duplicate", "already on the master resume"
		case len(plan.skills) >= room:
			item.State, item.Reason = "skipped", "the skills list is full"
			plan.skillsOver++
		default:
			plan.skills = append(plan.skills, sk)
			haveSkills[strings.ToLower(sk)] = true
		}
		plan.Sections["skills"].add(item)
	}
	return plan, nil
}

func nilIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func (s *Server) linkedInPreview(w http.ResponseWriter, r *http.Request) error {
	var body linkedInBody
	if err := decodeJSONLimit(w, r, &body, maxLinkedInBody); err != nil {
		return err
	}
	res, warnings, err := linkedInLoad(body)
	if err != nil {
		return err
	}
	plan, err := buildLinkedInPlan(r.Context(), s.store, res, warnings)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"files":         plan.Files,
		"warnings":      nonNil(plan.Warnings),
		"needs_profile": !plan.hasProfile,
		"applications":  plan.Sections["applications"],
		"positions":     plan.Sections["positions"],
		"education":     plan.Sections["education"],
		"skills":        plan.Sections["skills"],
		"notice":        "Review what will be added. Nothing is saved until you confirm. Contact details are never imported.",
	})
	return nil
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

type linkedInResult struct {
	Imported          int `json:"imported"`
	DuplicatesSkipped int `json:"duplicates_skipped"`
	Skipped           int `json:"skipped"`
}

func (s *Server) linkedInApply(w http.ResponseWriter, r *http.Request) error {
	var body linkedInBody
	if err := decodeJSONLimit(w, r, &body, maxLinkedInBody); err != nil {
		return err
	}
	chosen := map[string]bool{}
	for _, name := range body.Sections {
		if !slices.Contains(linkedInSections, name) {
			return validationError("sections", "unknown section "+name)
		}
		chosen[name] = true
	}
	if len(chosen) == 0 {
		return validationError("sections", "choose at least one section to import")
	}
	res, warnings, err := linkedInLoad(body)
	if err != nil {
		return err
	}
	ctx := r.Context()
	plan, err := buildLinkedInPlan(ctx, s.store, res, warnings)
	if err != nil {
		return err
	}
	if !plan.hasProfile {
		return &apiError{Status: http.StatusConflict, Code: "no_profile",
			Message: "Import needs a master resume; add your name and skills on the Resume page first."}
	}

	out := map[string]linkedInResult{}
	for name := range chosen {
		sec := plan.Sections[name]
		out[name] = linkedInResult{DuplicatesSkipped: sec.Duplicate, Skipped: sec.Skipped}
	}
	err = s.store.WithTx(ctx, func(tx *store.Store) error {
		cur, err := tx.GetMaster(ctx)
		if err != nil {
			return err
		}
		if chosen["applications"] {
			for _, a := range plan.apps {
				var url, date, notes *string
				if a.URL != "" {
					url = &a.URL
				}
				if a.DateApplied != "" {
					date = &a.DateApplied
				}
				if a.Notes != "" {
					notes = &a.Notes
				}
				job, err := tx.CreateJob(ctx, models.Job{Source: "manual", CompanyName: a.Company, PositionTitle: a.Title, ListingURL: url})
				if err != nil {
					return err
				}
				if _, err := tx.CreateApplication(ctx, models.Application{JobID: job.ID, Status: "Applied", DateApplied: date, Notes: notes}); err != nil {
					return err
				}
			}
			res := out["applications"]
			res.Imported = len(plan.apps)
			out["applications"] = res
		}
		if chosen["positions"] {
			for i, e := range plan.exps {
				e.SortOrder = int64(len(cur.Experiences) + i)
				if _, err := tx.CreateExperience(ctx, e); err != nil {
					return err
				}
			}
			res := out["positions"]
			res.Imported = len(plan.exps)
			out["positions"] = res
		}
		if chosen["education"] {
			for i, e := range plan.edus {
				e.SortOrder = int64(len(cur.Education) + i)
				if _, err := tx.CreateEducation(ctx, e); err != nil {
					return err
				}
			}
			res := out["education"]
			res.Imported = len(plan.edus)
			out["education"] = res
		}
		if chosen["skills"] && len(plan.skills) > 0 {
			p := *cur.Profile
			p.Skills = append(append([]string{}, p.Skills...), plan.skills...)
			if _, err := tx.UpsertProfile(ctx, p); err != nil {
				return err
			}
			res := out["skills"]
			res.Imported = len(plan.skills)
			out["skills"] = res
		}
		return nil
	})
	if err != nil {
		var apiErr *apiError
		if errors.As(err, &apiErr) {
			return apiErr
		}
		return storeError(err, "Resume")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}
