package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/docx"
	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/pdf"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func (s *Server) applicationPacket(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var input exportRequest
	if err := decodeJSON(w, r, &input); err != nil {
		return err
	}
	if input.Format != "" && input.Format != "zip" {
		return validationError("format", "Export an application packet as a ZIP.")
	}
	style := strings.TrimSpace(input.Style)
	if !pdf.ValidStyle(style) {
		return validationError("style", "Choose a resume style.")
	}
	if style == "" {
		style = pdf.StyleClassic
	}

	ctx := r.Context()
	var tailored models.TailoredResume
	var job models.Job
	var drafts []models.ApplicationDraft
	if err := s.store.WithTx(ctx, func(tx *store.Store) error {
		tailored, err = tx.GetTailored(ctx, id)
		if err != nil {
			return storeError(err, "Tailored resume")
		}
		job, err = tx.GetJob(ctx, tailored.JobID)
		if err != nil {
			return storeError(err, "Job")
		}
		drafts, err = tx.ListDrafts(ctx, job.ID)
		if err != nil {
			return storeError(err, "Application drafts")
		}
		return nil
	}); err != nil {
		return err
	}
	name := fileName(job.CompanyName, job.PositionTitle, "Application packet")
	pdfBytes, err := s.makePDF(tailored.Content, "resume.pdf", style)
	if err != nil {
		return pdfFailed()
	}
	docxBytes, err := docx.RenderStyled(tailored.Content, style)
	if err != nil {
		return internal()
	}
	posting := fmt.Sprintf("# %s\n\n%s\n\nSource: %s\n\n%s\n", job.PositionTitle, job.CompanyName,
		stringValue(job.ListingURL), stringValue(job.RawText))

	type member struct {
		name string
		data []byte
	}
	members := []member{{"resume.pdf", pdfBytes}, {"resume.docx", docxBytes}, {"listing.md", []byte(posting)}}
	chosen := latestPacketDrafts(drafts)
	ids := make([]int64, 0, len(chosen))
	if len(chosen) > 0 {
		var copy strings.Builder
		copy.WriteString("# Application drafts\n")
		for _, draft := range chosen {
			ids = append(ids, draft.ID)
			fmt.Fprintf(&copy, "\n## %s\n\n%s\n", draft.Prompt, strings.TrimSpace(draft.Content))
		}
		members = append(members, member{"drafts.md", []byte(copy.String())})
	}
	fileNames := make([]string, 0, len(members))
	for _, entry := range members {
		fileNames = append(fileNames, entry.name)
	}
	manifest, err := json.MarshalIndent(struct {
		Schema           int      `json:"schema"`
		JobID            int64    `json:"job_id"`
		TailoredResumeID int64    `json:"tailored_resume_id"`
		DraftIDs         []int64  `json:"draft_ids"`
		ExportedAt       string   `json:"exported_at"`
		Files            []string `json:"files"`
	}{1, job.ID, tailored.ID, ids, time.Now().UTC().Format(time.RFC3339), fileNames}, "", "  ")
	if err != nil {
		return err
	}
	members = append(members, member{"packet.json", manifest})

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, entry := range members {
		file, err := archive.Create(entry.name)
		if err != nil {
			return err
		}
		if _, err := file.Write(entry.data); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", contentDisposition(name+".zip"))
	w.Header().Set("Content-Length", strconv.Itoa(buffer.Len()))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buffer.Bytes())
	return nil
}

func latestPacketDrafts(drafts []models.ApplicationDraft) []models.ApplicationDraft {
	type group struct{ kind, prompt string }
	latest := make(map[group]models.ApplicationDraft)
	for _, draft := range drafts {
		key := group{draft.Kind, strings.ToLower(strings.TrimSpace(draft.Prompt))}
		if draft.ID > latest[key].ID {
			latest[key] = draft
		}
	}
	out := make([]models.ApplicationDraft, 0, len(latest))
	for _, draft := range latest {
		out = append(out, draft)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
