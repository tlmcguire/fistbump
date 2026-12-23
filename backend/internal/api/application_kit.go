package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/pdf"
	"github.com/tlmcguire/fistbump/backend/internal/render"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// kitMaxBytes caps the uncompressed size of everything in one application kit. A kit holds a
// resume, a cover letter, a posting and notes, so anything near the cap means runaway text.
const kitMaxBytes = 8 << 20

var errKitTooLarge = errors.New("application kit is too large")

// kitInput is everything the kit is made from, read from local storage. The builder is pure: no
// clock, no network, no model, so the same input gives the same bytes.
type kitInput struct {
	Application models.Application
	Job         models.Job
	Events      []models.ApplicationEvent
	// ResumeText is the resume used for this application; ResumeSource says which one it was.
	ResumeText   string
	ResumeSource string
	// ResumePDF is nil when the renderer is unavailable.
	ResumePDF   []byte
	CoverLetter *models.ApplicationDraft
}

type kitMember struct {
	name string
	data []byte
}

// kitFixedTime is the timestamp on every entry, so equal inputs give equal archives. ZIP cannot
// store dates before 1980.
var kitFixedTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// kitEntryName reports whether name is a safe relative path inside the archive: no empty,
// "." or ".." segments, no backslashes, no drive letters, no control characters.
func kitEntryName(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(strings.TrimSuffix(name, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// kitFolder is the top-level folder name inside the archive, made from the company and role.
func kitFolder(job models.Job) string {
	folder := fileName(job.CompanyName, job.PositionTitle, "Application kit")
	if !kitEntryName(folder) || strings.Contains(folder, "/") {
		return "Application kit"
	}
	return folder
}

func orNone(s *string) string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return ""
	}
	return strings.TrimSpace(*s)
}

func kitDate(stamp string) string {
	if len(stamp) >= 10 {
		return stamp[:10]
	}
	return stamp
}

// buildKit assembles the kit archive. Parts that do not exist are listed in README.txt rather than
// failing the export.
func buildKit(in kitInput) ([]byte, error) {
	var members []kitMember
	var included, missing []string
	add := func(name string, data []byte) {
		members = append(members, kitMember{name, data})
		included = append(included, name)
	}

	if strings.TrimSpace(in.ResumeText) == "" {
		missing = append(missing, "resume.pdf and resume.txt: no resume is stored for this application")
	} else {
		if in.ResumePDF != nil {
			add("resume.pdf", in.ResumePDF)
		} else {
			missing = append(missing, "resume.pdf: the PDF could not be made, resume.txt has the same text")
		}
		add("resume.txt", []byte(strings.TrimSpace(in.ResumeText)+"\n"))
	}
	if in.CoverLetter != nil && strings.TrimSpace(in.CoverLetter.Content) != "" {
		add("cover-letter.txt", []byte(strings.TrimSpace(in.CoverLetter.Content)+"\n"))
	} else {
		missing = append(missing, "cover-letter.txt: no cover letter draft is saved for this job")
	}
	if text := postingText(in.Job); text != "" {
		add("posting.txt", []byte(text))
	} else {
		missing = append(missing, "posting.txt: the job has no stored posting text")
	}
	add("notes.md", []byte(kitNotes(in)))

	readme := kitReadme(in, included, missing)
	ordered := append([]kitMember{}, members...)
	ordered = append(ordered, kitMember{"README.txt", []byte(readme)})

	folder := kitFolder(in.Job)
	var total int
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, entry := range ordered {
		name := folder + "/" + entry.name
		if !kitEntryName(name) {
			return nil, fmt.Errorf("unsafe kit entry name %q", name)
		}
		if total += len(entry.data); total > kitMaxBytes {
			return nil, errKitTooLarge
		}
		file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: kitFixedTime})
		if err != nil {
			return nil, err
		}
		if _, err := file.Write(entry.data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// postingText is the snapshot of the listing: the title, company, address and capture date first,
// so the record survives the listing being taken down.
func postingText(job models.Job) string {
	body := orNone(job.RawText)
	if body == "" {
		body = orNone(job.Description)
	}
	if body == "" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\nCompany: %s\n", job.PositionTitle, job.CompanyName)
	if url := orNone(job.ListingURL); url != "" {
		fmt.Fprintf(&b, "URL: %s\n", url)
	}
	if loc := orNone(job.Location); loc != "" {
		fmt.Fprintf(&b, "Location: %s\n", loc)
	}
	fmt.Fprintf(&b, "Captured: %s\n\n", kitDate(job.CreatedAt))
	b.WriteString(body + "\n")
	return b.String()
}

func kitNotes(in kitInput) string {
	app, job := in.Application, in.Job
	var b strings.Builder
	fmt.Fprintf(&b, "# %s at %s\n\n", job.PositionTitle, job.CompanyName)
	fmt.Fprintf(&b, "- Stage: %s\n", app.Status)
	if d := orNone(app.DateApplied); d != "" {
		fmt.Fprintf(&b, "- Applied: %s\n", d)
	}
	if d := orNone(app.NextStepDate); d != "" {
		fmt.Fprintf(&b, "- Next step: %s\n", d)
	}
	fmt.Fprintf(&b, "- Tracked since: %s\n", kitDate(app.CreatedAt))
	b.WriteString("\n## Notes\n\n")
	if n := orNone(app.Notes); n != "" {
		b.WriteString(n + "\n")
	} else {
		b.WriteString("No notes.\n")
	}
	b.WriteString("\n## Activity\n\n")
	if len(in.Events) == 0 {
		b.WriteString("No activity recorded.\n")
	}
	for _, e := range in.Events {
		line := fmt.Sprintf("- %s  %s", kitDate(e.CreatedAt), e.Kind)
		if d := strings.Join(strings.Fields(e.Detail), " "); d != "" {
			line += ": " + d
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func kitReadme(in kitInput, included, missing []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Application kit: %s at %s\n\n", in.Job.PositionTitle, in.Job.CompanyName)
	b.WriteString("Made on this computer from data Fistbump already stored. Nothing was fetched or generated.\n\nIncluded:\n")
	labels := map[string]string{
		"resume.pdf":       "the resume (" + in.ResumeSource + ")",
		"resume.txt":       "the same resume as text",
		"cover-letter.txt": "the latest cover letter draft",
		"posting.txt":      "the job posting as it was captured",
		"notes.md":         "application notes and activity",
	}
	for _, name := range included {
		fmt.Fprintf(&b, "- %s: %s\n", name, labels[name])
	}
	if len(missing) > 0 {
		b.WriteString("\nNot included:\n")
		for _, m := range missing {
			fmt.Fprintf(&b, "- %s\n", m)
		}
	}
	return b.String()
}

// loadKitInput reads everything a kit needs in one transaction.
func (s *Server) loadKitInput(ctx context.Context, id int64) (kitInput, error) {
	var in kitInput
	err := s.store.WithTx(ctx, func(tx *store.Store) error {
		app, err := tx.GetApplication(ctx, id)
		if err != nil {
			return storeError(err, "Application")
		}
		in.Application = app
		if in.Job, err = tx.GetJob(ctx, app.JobID); err != nil {
			return storeError(err, "Job")
		}
		if in.Events, err = tx.ListApplicationEvents(ctx, id); err != nil {
			return storeError(err, "Application events")
		}
		if app.TailoredResumeID != nil {
			t, err := tx.GetTailored(ctx, *app.TailoredResumeID)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return storeError(err, "Tailored resume")
			}
			if err == nil {
				in.ResumeText, in.ResumeSource = t.Content, "tailored for this job"
			}
		}
		if strings.TrimSpace(in.ResumeText) == "" && app.BaseResumeID != nil {
			r, err := tx.GetResume(ctx, *app.BaseResumeID)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return storeError(err, "Resume")
			}
			if err == nil {
				in.ResumeText, in.ResumeSource = r.Content, "base resume "+r.VersionLabel
			}
		}
		if strings.TrimSpace(in.ResumeText) == "" {
			master, err := tx.GetMaster(ctx)
			if err != nil {
				return err
			}
			if master.Profile != nil {
				in.ResumeText, in.ResumeSource = render.Master(master), "base resume"
			}
		}
		drafts, err := tx.ListDrafts(ctx, app.JobID)
		if err != nil {
			return storeError(err, "Application drafts")
		}
		for i := range drafts {
			d := drafts[i]
			if d.Kind == "cover_letter" && (in.CoverLetter == nil || d.ID > in.CoverLetter.ID) {
				in.CoverLetter = &d
			}
		}
		return nil
	})
	return in, err
}

// appKit handles GET /v1/applications/{id}/kit: a ZIP of the resume (PDF and text), cover letter,
// posting snapshot and notes for one application. It is built from stored data only.
func (s *Server) appKit(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	in, err := s.loadKitInput(ctx, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(in.ResumeText) != "" {
		if data, err := s.makePDF(in.ResumeText, "resume.pdf", pdf.StyleClassic); err == nil {
			in.ResumePDF = data
		}
	}
	body, err := buildKit(in)
	if errors.Is(err, errKitTooLarge) {
		return validationFailed("This application has too much text to bundle (limit 8 MB).")
	}
	if err != nil {
		return internal()
	}
	if err := s.store.AddApplicationEvent(ctx, id, store.AppEventKitExported, "", ""); err != nil {
		return storeError(err, "Application events")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition(kitFolder(in.Job)+".zip"))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	return nil
}
