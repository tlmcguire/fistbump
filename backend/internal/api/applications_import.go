package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 36: bring an existing application list in. One route parses a CSV (or a JSON row array),
// validates and dedupes every row, previews them with dry_run, and commits the good rows in a
// single transaction. Imported jobs are stubs with source "manual": the jobs table's source CHECK
// constraint cannot be extended without an unsafe table rebuild, and no feature reads the source
// of a stub.

const maxImportCSVBody = 1 << 20 // 1 MiB
const maxImportRows = 2000

// importColumnMap maps normalized header names (case and punctuation insensitive) to import fields,
// so exports, spreadsheets and hand-made files all parse. Extra columns are ignored.
var importColumnMap = map[string]string{
	"company": "company", "employer": "company", "organization": "company",
	"title": "title", "position": "title", "positiontitle": "title", "role": "title", "jobtitle": "title",
	"status": "status", "stage": "status",
	"dateapplied": "date_applied", "applied": "date_applied", "appliedon": "date_applied", "date": "date_applied",
	"nextstepdate": "next_step_date", "nextstep": "next_step_date", "nextstepon": "next_step_date", "followupdate": "next_step_date",
	"notes": "notes", "note": "notes", "comments": "notes",
	"listingurl": "listing_url", "url": "listing_url", "link": "listing_url", "postingurl": "listing_url", "joburl": "listing_url",
}

type importRow struct {
	Index        int      `json:"index"`
	Company      string   `json:"company"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	DateApplied  string   `json:"date_applied"`
	NextStepDate string   `json:"next_step_date"`
	Notes        string   `json:"notes"`
	ListingURL   string   `json:"listing_url"`
	State        string   `json:"state"` // ok, duplicate, invalid
	Reason       string   `json:"reason,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
}

func normImportKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func importDateValue(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", true
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func importStatusValue(v string) (string, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "Saved", ""
	}
	switch strings.ToLower(v) {
	case "saved":
		return "Saved", ""
	case "applied":
		return "Applied", ""
	case "interviewing", "interview":
		return "Interviewing", ""
	case "offered", "offer":
		return "Offered", ""
	case "rejected":
		return "Rejected", ""
	}
	// Documented choice: an unknown status defaults to Saved with a warning, not a rejected row.
	return "Saved", fmt.Sprintf("unknown status %q defaulted to Saved", v)
}

// classifyImportRow validates one raw row (field -> value) into an importRow with its state.
func classifyImportRow(index int, raw map[string]string) importRow {
	row := importRow{
		Index:        index,
		Company:      strings.TrimSpace(raw["company"]),
		Title:        strings.TrimSpace(raw["title"]),
		DateApplied:  strings.TrimSpace(raw["date_applied"]),
		NextStepDate: strings.TrimSpace(raw["next_step_date"]),
		Notes:        strings.TrimSpace(raw["notes"]),
		ListingURL:   strings.TrimSpace(raw["listing_url"]),
	}
	if row.Company == "" || row.Title == "" {
		row.State = "invalid"
		row.Reason = "company and title are required"
		return row
	}
	status, warn := importStatusValue(raw["status"])
	row.Status = status
	if warn != "" {
		row.Warnings = append(row.Warnings, warn)
	}
	date, ok := importDateValue(row.DateApplied)
	if !ok {
		row.State = "invalid"
		row.Reason = fmt.Sprintf("date_applied %q is not a date; use YYYY-MM-DD", row.DateApplied)
		return row
	}
	row.DateApplied = date
	next, ok := importDateValue(row.NextStepDate)
	if !ok {
		row.State = "invalid"
		row.Reason = fmt.Sprintf("next_step_date %q is not a date; use YYYY-MM-DD", row.NextStepDate)
		return row
	}
	row.NextStepDate = next
	row.State = "ok"
	return row
}

// importKey is the dedupe identity: the listing URL when present, else company + title + date.
func importKey(row importRow) string {
	if u := strings.ToLower(row.ListingURL); u != "" {
		return "url:" + u
	}
	return "ct:" + strings.ToLower(row.Company) + "|" + strings.ToLower(row.Title) + "|" + row.DateApplied
}

func importURLKey(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

func importCTKey(company, title, date string) string {
	return "ct:" + strings.ToLower(strings.TrimSpace(company)) + "|" + strings.ToLower(strings.TrimSpace(title)) + "|" + date
}

// parseImportCSV reads CSV text into a header row and record rows. A leading BOM is stripped and a
// semicolon-separated file (common Excel export) is detected and reported.
func parseImportCSV(text string) (header []string, rows [][]string, note string, err error) {
	text = strings.TrimPrefix(text, "\ufeff")
	comma := ','
	if first := text; first != "" {
		if i := strings.IndexAny(first, "\r\n"); i >= 0 {
			first = first[:i]
		}
		if !strings.Contains(first, ",") && strings.Contains(first, ";") {
			comma = ';'
			note = "Semicolon separator detected and used."
		}
	}
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = comma
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	recs, err := r.ReadAll()
	if err != nil {
		return nil, nil, note, err
	}
	if len(recs) == 0 {
		return nil, nil, note, fmt.Errorf("the CSV is empty")
	}
	return recs[0], recs[1:], note, nil
}

// appImportCSV handles POST /v1/applications/import: { csv?, rows?, dry_run?, include_duplicates? }.
func (s *Server) appImportCSV(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		CSV               string           `json:"csv"`
		Rows              []map[string]any `json:"rows"`
		DryRun            bool             `json:"dry_run"`
		IncludeDuplicates bool             `json:"include_duplicates"`
	}
	if err := decodeJSONLimit(w, r, &body, maxImportCSVBody); err != nil {
		return err
	}

	var rawRows []map[string]string
	var note string
	if strings.TrimSpace(body.CSV) != "" {
		header, records, n, err := parseImportCSV(body.CSV)
		if err != nil {
			return validationError("csv", err.Error())
		}
		note = n
		columns := map[int]string{}
		hasCompany, hasTitle := false, false
		for i, cell := range header {
			field, ok := importColumnMap[normImportKey(cell)]
			if !ok {
				continue
			}
			columns[i] = field
			switch field {
			case "company":
				hasCompany = true
			case "title":
				hasTitle = true
			}
		}
		if !hasCompany && !hasTitle {
			return validationError("csv", "the CSV needs a company or title column")
		}
		for _, rec := range records {
			if len(rec) == 0 {
				continue
			}
			empty := true
			for _, cell := range rec {
				if strings.TrimSpace(cell) != "" {
					empty = false
					break
				}
			}
			if empty {
				continue
			}
			raw := map[string]string{}
			for i, field := range columns {
				if i < len(rec) {
					raw[field] = rec[i]
				}
			}
			rawRows = append(rawRows, raw)
		}
	} else if len(body.Rows) > 0 {
		for _, row := range body.Rows {
			raw := map[string]string{}
			for k, v := range row {
				if s, ok := v.(string); ok {
					raw[normImportKey(k)] = s
				}
			}
			rawRows = append(rawRows, raw)
		}
	} else {
		return validationError("csv", "provide a csv string or a rows array")
	}

	return s.importFromRawRows(r.Context(), w, rawRows, note, body.DryRun, body.IncludeDuplicates)
}

// importFromRawRows validates, dedupes and previews or commits the parsed rows.
func (s *Server) importFromRawRows(ctx context.Context, w http.ResponseWriter, rawRows []map[string]string, note string, dryRun, includeDuplicates bool) error {
	if len(rawRows) > maxImportRows {
		return validationError("csv", fmt.Sprintf("import is limited to %d rows", maxImportRows))
	}
	identities, err := s.store.JobIdentities(ctx)
	if err != nil {
		return storeError(err, "Application")
	}
	urlSeen := map[string]bool{}
	ctSeen := map[string]bool{}
	for _, it := range identities {
		if u := importURLKey(it.ListingURL); u != "" {
			urlSeen[u] = true
		}
		date := ""
		if it.DateApplied != nil {
			date = *it.DateApplied
		}
		ctSeen[importCTKey(it.CompanyName, it.PositionTitle, date)] = true
	}

	rows := make([]importRow, 0, len(rawRows))
	seen := map[string]bool{}
	counts := map[string]int{"total": len(rawRows), "ok": 0, "duplicate": 0, "invalid": 0, "warnings": 0}
	for i, raw := range rawRows {
		row := classifyImportRow(i+1, raw)
		if row.State == "ok" {
			url := importURLKey(row.ListingURL)
			dup := seen[importKey(row)] ||
				(url != "" && urlSeen[url]) ||
				ctSeen[importCTKey(row.Company, row.Title, row.DateApplied)]
			if dup {
				row.State = "duplicate"
				row.Reason = "matches an existing application by listing URL or company, title and date"
			} else {
				seen[importKey(row)] = true
			}
		}
		counts[row.State]++
		counts["warnings"] += len(row.Warnings)
		rows = append(rows, row)
	}
	// "Import anyway" commits duplicates instead of skipping them.
	duplicatesSkipped := 0
	if !includeDuplicates {
		duplicatesSkipped = counts["duplicate"]
	}

	if dryRun {
		writeJSON(w, http.StatusOK, map[string]any{
			"counts": counts,
			"rows":   rows,
			"note":   note,
			"cap":    maxImportRows,
		})
		return nil
	}

	commit := make([]importRow, 0, len(rows))
	for _, row := range rows {
		if row.State == "ok" || (row.State == "duplicate" && includeDuplicates) {
			commit = append(commit, row)
		}
	}
	if _, err := s.store.GetProfile(ctx); err != nil {
		return &apiError{Status: http.StatusConflict, Code: "no_profile",
			Message: "Import needs a master resume; add your name and skills on the Resume page first."}
	}
	if err := s.store.WithTx(ctx, func(tx *store.Store) error {
		for _, row := range commit {
			var url, date, next, notes *string
			if row.ListingURL != "" {
				url = &row.ListingURL
			}
			if row.DateApplied != "" {
				date = &row.DateApplied
			}
			if row.NextStepDate != "" {
				next = &row.NextStepDate
			}
			if row.Notes != "" {
				notes = &row.Notes
			}
			job, err := tx.CreateJob(ctx, models.Job{
				Source: "manual", CompanyName: row.Company, PositionTitle: row.Title, ListingURL: url,
			})
			if err != nil {
				return err
			}
			_, err = tx.CreateApplication(ctx, models.Application{
				JobID: job.ID, Status: row.Status, DateApplied: date, NextStepDate: next, Notes: notes,
			})
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return storeError(err, "Application")
	}

	warnings := []string{}
	for _, row := range commit {
		for _, warn := range row.Warnings {
			if len(warnings) < 50 {
				warnings = append(warnings, fmt.Sprintf("row %d: %s", row.Index, warn))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imported":           len(commit),
		"duplicates_skipped": duplicatesSkipped,
		"invalid_skipped":    counts["invalid"],
		"warnings":           warnings,
	})
	return nil
}
