package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/db"
)

// Item 60: a restore drill. A backup nobody has restored is a hope, not a backup, so this takes a full JSON
// export (or, with no document, a fresh export of the live data), restores it into a scratch database in a
// temporary folder, and checks that every table came back with the same rows. The live database is only ever
// read: the restore goes to a different file that is deleted afterwards.

// maxDrillIDs caps the ids listed per table in a diff, so a badly broken export still gives a short answer.
const maxDrillIDs = 20

type drillTable struct {
	Expected   int     `json:"expected"`
	Restored   int     `json:"restored"`
	MissingIDs []int64 `json:"missing_ids"`
	Changed    int     `json:"changed"` // rows that came back with different content
	OK         bool    `json:"ok"`
}

type drillResult struct {
	OK            bool                  `json:"ok"`
	Source        string                `json:"source"` // "file" or "live"
	SchemaVersion int                   `json:"schema_version"`
	ExportedAt    string                `json:"exported_at"`
	Tables        map[string]drillTable `json:"tables"`
	Problems      []string              `json:"problems"`
	RowsChecked   int                   `json:"rows_checked"`
	DurationMS    int64                 `json:"duration_ms"`
}

// backupDrill handles POST /v1/backup/drill with {"document": <full export>} or {} for the live data.
func (s *Server) backupDrill(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Document json.RawMessage `json:"document"`
		// DocumentText is the file's text as it was read, so a file that is cut short or is not JSON is
		// reported here with a reason instead of failing before the drill runs.
		DocumentText *string `json:"document_text"`
	}
	if err := decodeJSONLimit(w, r, &body, maxExportBytes+(1<<20)); err != nil {
		return err
	}
	start := time.Now()
	res := drillResult{Source: "file", Tables: map[string]drillTable{}, Problems: []string{}}
	raw := body.Document
	if body.DocumentText != nil {
		raw = json.RawMessage(*body.DocumentText)
		if len(bytes.TrimSpace(raw)) == 0 {
			raw = json.RawMessage(`""`) // an empty file is not a valid export; the drill says so
		}
	} else if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		res.Source = "live"
		doc, err := s.exportDocument(r.Context())
		if err != nil {
			return err
		}
		if raw, err = json.Marshal(doc); err != nil {
			return err
		}
	}
	s.runDrill(r.Context(), raw, &res)
	res.OK = len(res.Problems) == 0
	res.DurationMS = time.Since(start).Milliseconds()
	writeJSON(w, http.StatusOK, res)
	return nil
}

// exportDocument is the document GET /v1/export/full sends, read from the live database.
func (s *Server) exportDocument(ctx context.Context) (map[string]any, error) {
	data := map[string]any{}
	for _, table := range exportTables {
		rows, err := readTable(ctx, s.db, table)
		if err != nil {
			return nil, err
		}
		data[table] = rows
	}
	settings, err := readSettings(ctx, s.db)
	if err != nil {
		return nil, err
	}
	data["settings"] = settings
	return map[string]any{"schema_version": exportSchemaVersion, "exported_at": time.Now().UTC().Format(time.RFC3339), "data": data}, nil
}

// runDrill restores raw into a scratch database and fills res. Every reason it fails is a line in res.Problems.
func (s *Server) runDrill(ctx context.Context, raw []byte, res *drillResult) {
	fail := func(format string, args ...any) { res.Problems = append(res.Problems, fmt.Sprintf(format, args...)) }

	var doc struct {
		SchemaVersion int                        `json:"schema_version"`
		ExportedAt    string                     `json:"exported_at"`
		Data          map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		fail("The file is not a valid Fistbump export (%v). It may be cut short or damaged.", err)
		return
	}
	res.SchemaVersion, res.ExportedAt = doc.SchemaVersion, doc.ExportedAt
	if doc.SchemaVersion != exportSchemaVersion {
		fail("This export is schema version %d; this app restores version %d.", doc.SchemaVersion, exportSchemaVersion)
		return
	}
	if doc.Data == nil {
		fail("The export has no data section.")
		return
	}
	known := map[string]bool{"settings": true}
	for _, t := range exportTables {
		known[t] = true
	}
	for key := range doc.Data {
		if !known[key] {
			fail("The export has an unknown section %q.", key)
		}
	}
	for _, t := range exportTables {
		if _, ok := doc.Data[t]; !ok {
			fail("The export is missing the %s section, so a restore would lose it.", t)
		}
	}
	// the rows as the file states them, by table, before anything is restored
	expected := map[string][]map[string]any{}
	for _, t := range exportTables {
		if len(doc.Data[t]) == 0 {
			continue
		}
		var rows []map[string]any
		if err := json.Unmarshal(doc.Data[t], &rows); err != nil {
			fail("The %s section is not a list of rows.", t)
			continue
		}
		expected[t] = rows
	}
	if len(res.Problems) > 0 {
		return
	}

	dir, err := os.MkdirTemp("", "fistbump-drill-")
	if err != nil {
		fail("Could not make a scratch folder: %v", err)
		return
	}
	defer os.RemoveAll(dir)
	scratch, err := db.Open(filepath.Join(dir, "scratch.db"))
	if err != nil {
		fail("Could not make a scratch database: %v", err)
		return
	}
	defer scratch.Close()

	// commitImport only ever touches the database the Server it is called on holds: here, the scratch one.
	restorer := &Server{db: scratch}
	if _, _, err := restorer.commitImport(ctx, doc.Data); err != nil {
		fail("The restore failed: %v", err)
		return
	}

	for _, t := range exportTables {
		want := expected[t]
		got, err := readTable(ctx, scratch, t)
		if err != nil {
			fail("Could not read %s back from the scratch database: %v", t, err)
			continue
		}
		byID := map[int64]string{}
		for _, row := range got {
			if id, ok := rowID(row); ok {
				byID[id], _ = canonical(row)
			}
		}
		entry := drillTable{Expected: len(want), Restored: len(got), MissingIDs: []int64{}}
		for _, row := range want {
			res.RowsChecked++
			id, ok := rowID(row)
			if !ok {
				continue
			}
			if have, found := byID[id]; !found {
				entry.MissingIDs = append(entry.MissingIDs, id)
			} else if want, _ := canonical(row); want != have {
				entry.Changed++
			}
		}
		sort.Slice(entry.MissingIDs, func(i, j int) bool { return entry.MissingIDs[i] < entry.MissingIDs[j] })
		total := len(entry.MissingIDs)
		if total > maxDrillIDs {
			entry.MissingIDs = entry.MissingIDs[:maxDrillIDs]
		}
		entry.OK = entry.Expected == entry.Restored && total == 0 && entry.Changed == 0
		res.Tables[t] = entry
		if !entry.OK {
			fail("%s: the file has %d rows, the restore has %d (%d missing, %d changed).", t, entry.Expected, entry.Restored, total, entry.Changed)
		}
	}

	// settings: every non-secret setting in the file must come back
	var settings map[string]any
	if len(doc.Data["settings"]) > 0 {
		_ = json.Unmarshal(doc.Data["settings"], &settings)
	}
	wantSettings := 0
	for k := range settings {
		if !secretSetting(k) {
			wantSettings++
		}
	}
	var gotSettings int
	_ = scratch.QueryRowContext(ctx, "SELECT COUNT(*) FROM settings").Scan(&gotSettings)
	st := drillTable{Expected: wantSettings, Restored: gotSettings, MissingIDs: []int64{}, OK: gotSettings >= wantSettings}
	res.Tables["settings"] = st
	res.RowsChecked += wantSettings
	if !st.OK {
		fail("settings: the file has %d settings, the restore has %d.", wantSettings, gotSettings)
	}
}

func rowID(row map[string]any) (int64, bool) {
	switch v := row["id"].(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	}
	return 0, false
}

// canonical is a row as sorted JSON, so a number that is 5 in the file and 5 in SQLite compares equal.
func canonical(row map[string]any) (string, error) {
	b, err := json.Marshal(row)
	return string(b), err
}
