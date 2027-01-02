package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 38: one JSON document with every user entity, and an import that restores it.
// Export is read-only and never includes secrets: API keys live in the OS keychain and
// are never stored in the settings table, and any settings row whose name looks like a
// secret is skipped anyway. Sealed documents (summary, notes, …) ship as their sealed
// form — readable only under the same data key — and an import blanks one sealed under
// another machine's key rather than storing it unreadable. Import validates rows against
// the live schema (PRAGMA table_info), reports invalid rows and id conflicts, and commits
// atomically.

const exportSchemaVersion = 1

// maxExportBytes caps the export document. Beyond it the ZIP backup in Settings is the
// better tool; the route says so instead of blocking the backend loop for minutes.
const maxExportBytes = 512 << 20

// exportTables are the user-data tables, in dependency order: every foreign key points
// at a table that comes earlier, so an import can insert in this order. settings is not
// here — it is a key/value table handled separately.
var exportTables = []string{
	"profile", "experiences", "bullet_bank", "education", "career_tracks", "answers", "answer_versions", "resumes", "jobs", "revisions",
	"suggestions", "tailored_resumes", "pipeline_templates", "applications", "application_drafts", "draft_decisions", "draft_blocks", "interviews", "batch_queue", "tracks", "resume_layouts", "interview_reflections", "interview_journal", "references",
	"saved_searches", "search_shortlist", "search_profiles",
}

// secretSetting reports a settings name that could hold a credential or a digest. The lock keeps
// its password and recovery-code hashes here, so "hash" is on the list; the export refuses to
// ship any of them even though the app itself needs them.
func secretSetting(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range []string{"key", "token", "secret", "password", "credential", "hash"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

// exportFull handles GET /v1/export/full: one readable JSON document with schema_version,
// exported_at, and every table's rows.
func (s *Server) exportFull(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	data := map[string]any{}
	for _, table := range exportTables {
		rows, err := readTable(ctx, s.db, table)
		if err != nil {
			return err
		}
		data[table] = rows
	}
	settings, err := readSettings(ctx, s.db)
	if err != nil {
		return err
	}
	data["settings"] = settings

	doc := map[string]any{
		"schema_version": exportSchemaVersion,
		"exported_at":    time.Now().UTC().Format(time.RFC3339),
		"data":           data,
	}
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if len(body) > maxExportBytes {
		return &apiError{Status: http.StatusRequestEntityTooLarge, Code: "export_too_large",
			Message: "the export would be larger than 512 MB; use the ZIP backup in Settings instead"}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
	return nil
}

// readTable returns every row of one table as objects, with bytes decoded to strings.
func readTable(ctx context.Context, db *sql.DB, table string) ([]map[string]any, error) {
	rows, err := db.QueryContext(ctx, `SELECT * FROM "`+table+`"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		dest := make([]any, len(cols))
		vals := make([]any, len(cols))
		for i := range vals {
			vals[i] = &dest[i]
		}
		if err := rows.Scan(vals...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, col := range cols {
			v := dest[i]
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			row[col] = v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// readSettings returns the settings as one object. Values are stored as JSON text; they
// are parsed here so the export is readable, and re-encoded on import. Settings whose
// name looks like a secret are skipped.
func readSettings(ctx context.Context, db *sql.DB) (map[string]any, error) {
	rows, err := db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		if secretSetting(key) {
			continue
		}
		var parsed any
		if json.Unmarshal([]byte(value), &parsed) == nil {
			out[key] = parsed
		} else {
			out[key] = value
		}
	}
	return out, rows.Err()
}

// badRow is one rejected import row: its index in the document and why.
type badRow struct {
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// tableReport is what the import says about one table.
type tableReport struct {
	Rows      int      `json:"rows"`
	Conflicts int      `json:"conflicts"`
	Invalid   []badRow `json:"invalid"`
}

// requiredColumns are the NOT NULL columns without a default: a row missing one cannot
// be inserted, so the import rejects it instead of letting SQLite fail mid-transaction.
func requiredColumns(ctx context.Context, db *sql.DB, table string) (cols []string, err error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(\"%s\")", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		if notnull == 1 && !dflt.Valid {
			cols = append(cols, name)
		}
	}
	return cols, rows.Err()
}

// importFull handles POST /v1/import/full. The body is the export document plus a
// dry_run flag. Dry run reports per-table counts, id conflicts and every invalid row
// and writes nothing. Commit inserts the valid rows in dependency order in one
// transaction: rows whose id already exists are skipped, and any failure rolls the
// whole import back, so invalid input changes nothing.
func (s *Server) importFull(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		DryRun        *bool                      `json:"dry_run"`
		SchemaVersion int                        `json:"schema_version"`
		ExportedAt    string                     `json:"exported_at"`
		Data          map[string]json.RawMessage `json:"data"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.DryRun == nil {
		return validationError("dry_run", "dry_run must be true or false")
	}
	if body.SchemaVersion != exportSchemaVersion {
		return validationError("schema_version", fmt.Sprintf("this export is schema version %d; the app understands version %d", body.SchemaVersion, exportSchemaVersion))
	}
	if body.Data == nil {
		return validationError("data", "data is required")
	}

	ctx := r.Context()
	known := map[string]bool{}
	for _, t := range exportTables {
		known[t] = true
	}
	known["settings"] = true
	for key := range body.Data {
		if !known[key] {
			return validationError("data", fmt.Sprintf("unknown section %q", key))
		}
	}

	tables := map[string]tableReport{}
	importable := 0
	totalConflicts := 0
	for _, table := range exportTables {
		report, err := validateTable(ctx, s.db, table, body.Data[table])
		if err != nil {
			return err
		}
		tables[table] = report
		importable += report.Rows
		totalConflicts += report.Conflicts
	}
	settingsReport, err := validateSettings(body.Data["settings"])
	if err != nil {
		return err
	}
	tables["settings"] = settingsReport

	result := map[string]any{
		"dry_run":        *body.DryRun,
		"schema_version": exportSchemaVersion,
		"tables":         tables,
	}
	if *body.DryRun {
		result["importable"] = importable
		result["conflicts"] = totalConflicts
		writeJSON(w, http.StatusOK, result)
		return nil
	}

	imported, conflicts, err := s.commitImport(ctx, body.Data)
	if err != nil {
		return err
	}
	result["imported"] = imported
	result["skipped_conflicts"] = conflicts
	writeJSON(w, http.StatusOK, result)
	return nil
}

// validateTable checks one document section against the live schema and reports counts,
// conflicts (ids already in the database) and invalid rows. It also returns the valid
// rows for the commit step.
func validateTable(ctx context.Context, db *sql.DB, table string, raw json.RawMessage) (tableReport, error) {
	report := tableReport{Invalid: []badRow{}}
	if len(raw) == 0 {
		return report, nil
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return report, validationError(table, "section must be an array of rows")
	}
	required, err := requiredColumns(ctx, db, table)
	if err != nil {
		return report, err
	}
	all, err := tableColumnNames(ctx, db, table)
	if err != nil {
		return report, err
	}
	existing, err := existingIDs(ctx, db, table)
	if err != nil {
		return report, err
	}
	for i, row := range rows {
		if row == nil {
			report.Invalid = append(report.Invalid, badRow{i, "row is not an object"})
			continue
		}
		for col := range row {
			if !all[col] {
				report.Invalid = append(report.Invalid, badRow{i, "unknown column " + col})
				row = nil
				break
			}
		}
		if row == nil {
			continue
		}
		for _, col := range required {
			if v, ok := row[col]; !ok || v == nil {
				report.Invalid = append(report.Invalid, badRow{i, "missing required column " + col})
				row = nil
				break
			}
		}
		if row == nil {
			continue
		}
		if id, ok := row["id"]; ok {
			if n, ok := id.(float64); ok && existing[int64(n)] {
				report.Conflicts++
				continue
			}
		}
		report.Rows++
	}
	return report, nil
}

// validateSettings checks the settings section: an object of scalar or JSON values.
func validateSettings(raw json.RawMessage) (tableReport, error) {
	report := tableReport{Invalid: []badRow{}}
	if len(raw) == 0 {
		return report, nil
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return report, validationError("settings", "section must be an object")
	}
	report.Rows = len(settings)
	return report, nil
}

// tableColumnNames lists every column of one table.
func tableColumnNames(ctx context.Context, db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(\"%s\")", table))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// existingIDs returns the ids already in one table, so the import can skip conflicts.
func existingIDs(ctx context.Context, db *sql.DB, table string) (map[int64]bool, error) {
	cols, err := tableColumnNames(ctx, db, table)
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	if !cols["id"] {
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM "`+table+`"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// commitImport inserts every valid row in dependency order inside one transaction.
// Rows whose id exists are skipped; anything that fails rolls the whole import back.
func (s *Server) commitImport(ctx context.Context, data map[string]json.RawMessage) (int, int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	rolledBack := false
	defer func() {
		if rolledBack {
			tx.Rollback()
		}
	}()

	imported, conflicts := 0, 0
	for _, table := range exportTables {
		if len(data[table]) == 0 {
			continue
		}
		var rows []map[string]any
		if err := json.Unmarshal(data[table], &rows); err != nil {
			rolledBack = true
			return 0, 0, validationError(table, "section must be an array of rows")
		}
		cols, err := tableColumnNames(ctx, s.db, table)
		if err != nil {
			rolledBack = true
			return 0, 0, err
		}
		required, err := requiredColumns(ctx, s.db, table)
		if err != nil {
			rolledBack = true
			return 0, 0, err
		}
		requiredSet := map[string]bool{}
		for _, c := range required {
			requiredSet[c] = true
		}
		existing, err := existingIDs(ctx, s.db, table)
		if err != nil {
			rolledBack = true
			return 0, 0, err
		}
		// Id order keeps self-referencing tables (resumes.base_resume_id) insertable.
		sort.SliceStable(rows, func(i, j int) bool {
			a, _ := rows[i]["id"].(float64)
			b, _ := rows[j]["id"].(float64)
			return a < b
		})
		for _, row := range rows {
			if row == nil {
				continue
			}
			skip := false
			for col := range row {
				if !cols[col] {
					skip = true
					break
				}
			}
			for col := range requiredSet {
				if v, ok := row[col]; !ok || v == nil {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			// A sealed document from another machine cannot be opened here; blank it so the
			// import never leaves a row the app cannot read.
			for col, v := range row {
				row[col] = store.ImportValue(table, col, v)
			}
			// A new database already holds the seeded "Main" track. While no resume uses it, the file's
			// version replaces it, so a restore keeps a renamed default track.
			if id, ok := row["id"].(float64); ok && table == "career_tracks" && id == 1 && existing[1] {
				res, err := tx.ExecContext(ctx, `UPDATE career_tracks SET name = ?, created_at = COALESCE(?, created_at)
					WHERE id = 1 AND name = 'Main' AND NOT EXISTS (SELECT 1 FROM resumes)`, row["name"], row["created_at"])
				if err != nil {
					rolledBack = true
					return 0, 0, fmt.Errorf("import failed on %s: %w; nothing was changed", table, err)
				}
				if n, _ := res.RowsAffected(); n == 1 {
					imported++
					continue
				}
			}
			if id, ok := row["id"].(float64); ok && existing[int64(id)] {
				conflicts++
				continue
			}
			names := make([]string, 0, len(row))
			values := make([]any, 0, len(row))
			for name, v := range row {
				names = append(names, name)
				values = append(values, v)
			}
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(names)), ",")
			stmt := fmt.Sprintf("INSERT INTO \"%s\" (%s) VALUES (%s)", table, strings.Join(names, ", "), placeholders)
			if _, err := tx.ExecContext(ctx, stmt, values...); err != nil {
				rolledBack = true
				return 0, 0, fmt.Errorf("import failed on %s: %w; nothing was changed", table, err)
			}
			imported++
		}
	}

	// settings: key/value upserts, re-encoding parsed values back to JSON text.
	if len(data["settings"]) > 0 {
		var settings map[string]any
		if err := json.Unmarshal(data["settings"], &settings); err != nil {
			rolledBack = true
			return 0, 0, validationError("settings", "section must be an object")
		}
		keys := make([]string, 0, len(settings))
		for k := range settings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if secretSetting(key) {
				continue
			}
			// The settings table stores string values as bare text (parseSetting) and
			// lists/numbers as JSON text; export keeps that distinction, so strings go
			// back verbatim and everything else is re-encoded.
			var text string
			switch v := settings[key].(type) {
			case string:
				text = v
			default:
				b, err := json.Marshal(v)
				if err != nil {
					rolledBack = true
					return 0, 0, validationError("settings", "value for "+key+" is not valid JSON")
				}
				text = string(b)
			}
			if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, text); err != nil {
				rolledBack = true
				return 0, 0, fmt.Errorf("import failed on settings: %w; nothing was changed", err)
			}
			imported++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return imported, conflicts, nil
}
