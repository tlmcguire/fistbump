package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 120: tracker import from Google Sheets CSV and Notion export JSON.
// Preview first (apply:false); import is idempotent by company+position+date.

type sheetRow struct {
	Company     string   `json:"company"`
	Position    string   `json:"position"`
	Status      string   `json:"status"`
	DateApplied *string  `json:"date_applied"`
	Notes       string   `json:"notes"`
	Valid       bool     `json:"valid"`
	Duplicate   bool     `json:"duplicate"` // already in the tracker, or repeated in this file
	Errors      []string `json:"errors"`
}

func parseSheetRows(format, data string) ([]sheetRow, error) {
	if format == "json" {
		var raw []map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(data, "\ufeff")), &raw); err != nil {
			return nil, err
		}
		rows := []sheetRow{}
		for _, m := range raw {
			// Notion names its properties as the column headings were typed.
			low := map[string]any{}
			for k, v := range m {
				low[strings.ToLower(strings.TrimSpace(k))] = v
			}
			m = low
			rows = append(rows, sheetRowFromMap(m))
		}
		return rows, nil
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(data, "\ufeff")))
	r.FieldsPerRecord = -1 // a short row is reported as a bad row, not as a bad file
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) < 1 {
		return []sheetRow{}, nil
	}
	head := map[string]int{}
	for i, h := range recs[0] {
		head[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(rec []string, names ...string) string {
		for _, n := range names {
			if idx, ok := head[n]; ok && idx < len(rec) {
				return strings.TrimSpace(rec[idx])
			}
		}
		return ""
	}
	rows := []sheetRow{}
	for _, rec := range recs[1:] {
		if len(rec) == 0 {
			continue
		}
		var date *string
		if d := get(rec, "date_applied", "date", "applied"); d != "" {
			date = &d
		}
		rows = append(rows, sheetRow{
			Company: get(rec, "company", "company_name", "employer"), Position: get(rec, "position", "title", "role", "position_title"),
			Status: normStatus(get(rec, "status", "stage")), DateApplied: date, Notes: get(rec, "notes", "note"),
		})
	}
	return rows, nil
}

func sheetRowFromMap(m map[string]any) sheetRow {
	str := func(names ...string) string {
		for _, n := range names {
			if v, ok := m[n].(string); ok {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	var date *string
	if d := str("date_applied", "date", "applied"); d != "" {
		date = &d
	}
	return sheetRow{
		Company: str("company", "company_name", "employer"), Position: str("position", "title", "role", "position_title"),
		Status: normStatus(str("status", "stage")), DateApplied: date, Notes: str("notes", "note"),
	}
}

func normStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "saved", "applied", "interviewing", "offered", "rejected":
		return strings.Title(strings.ToLower(s))
	case "interview":
		return "Interviewing"
	case "offer":
		return "Offered"
	}
	return "Saved"
}

func validateSheetRow(r sheetRow) sheetRow {
	r.Errors = []string{}
	if r.Company == "" {
		r.Errors = append(r.Errors, "missing company")
	}
	if r.Position == "" {
		r.Errors = append(r.Errors, "missing position")
	}
	if r.DateApplied != nil {
		if _, err := time.Parse("2006-01-02", *r.DateApplied); err != nil {
			r.Errors = append(r.Errors, "date must be YYYY-MM-DD")
		}
	}
	r.Valid = len(r.Errors) == 0
	return r
}

func (s *Server) sheetsImport(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Source string `json:"source"` // sheets | notion
		Format string `json:"format"` // csv | json
		Data   string `json:"data"`
		Apply  bool   `json:"apply"`
	}
	if err := decodeJSONLimit(w, r, &body, maxImportCSVBody); err != nil {
		return err
	}
	if body.Source != "sheets" && body.Source != "notion" {
		return validationError("source", "source must be sheets or notion")
	}
	if body.Format != "csv" && body.Format != "json" {
		return validationError("format", "format must be csv or json")
	}
	rows, err := parseSheetRows(body.Format, body.Data)
	if err != nil {
		return validationError("data", "could not parse the export")
	}
	// Importing the same export again must not add anything twice.
	existing, err := s.store.ListApplications(r.Context(), store.ApplicationFilter{Archived: "include"})
	if err != nil {
		return storeError(err, "Applications")
	}
	key := func(company, position string) string { return strings.ToLower(company + "|" + position) }
	seen := map[string]bool{}
	for _, a := range existing {
		seen[key(a.CompanyName, a.PositionTitle)] = true
	}
	for i := range rows {
		rows[i] = validateSheetRow(rows[i])
		if rows[i].Valid {
			k := key(rows[i].Company, rows[i].Position)
			rows[i].Duplicate = seen[k]
			seen[k] = true
		}
	}
	imported, skipped := 0, 0
	if body.Apply {
		if _, err := s.store.GetProfile(r.Context()); err != nil {
			return &apiError{Status: http.StatusConflict, Code: "no_profile",
				Message: "Import needs a master resume; add your name and skills on the Resume page first."}
		}
		for _, row := range rows {
			if !row.Valid || row.Duplicate {
				skipped++
				continue
			}
			raw := "Imported from " + body.Source
			// One transaction, so a failed application does not leave its job behind.
			err := s.store.WithTx(r.Context(), func(tx *store.Store) error {
				job, err := tx.CreateJob(r.Context(), models.Job{CompanyName: row.Company, PositionTitle: row.Position, Source: "manual", RawText: &raw})
				if err != nil {
					return err
				}
				_, err = tx.CreateApplication(r.Context(), models.Application{JobID: job.ID, Status: row.Status, DateApplied: row.DateApplied, Notes: &row.Notes})
				return err
			})
			if err != nil {
				skipped++
			} else {
				imported++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "imported": imported, "skipped": skipped, "applied": body.Apply})
	return nil
}
