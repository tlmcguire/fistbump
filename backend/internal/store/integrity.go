package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Item 70: the database integrity check. It asks SQLite whether the file is sound (quick_check or
// integrity_check, then foreign_key_check), then looks for what the schema's own rules should have
// prevented: rows that point at a row that is gone, drafts of a deleted job, an FTS index that drifted
// from its catalog, and settings rows no build knows. Every problem names its severity, how many rows
// it covers and what it means in plain words. Only the safe classes carry a repair, and a repair is a
// separate call the person makes (see RepairIntegrity); checking never changes a row.

// Integrity severities, worst first.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
	SeverityInfo    = "info"
)

// Repair kinds. A problem without one is reported only, with guidance in its explanation.
const (
	RepairRebuildIndex = "rebuild_index"
	RepairNullRef      = "null_reference"
	RepairDropOrphans  = "drop_orphans"
	RepairDropSettings = "drop_settings"
)

// ErrNoRepair means the problem asked for is not there any more, or has no safe repair.
var ErrNoRepair = errors.New("that problem has no safe repair, or it is no longer there")

// IntegrityProblem is one class of problem the check found.
type IntegrityProblem struct {
	// ID is stable for the same problem across checks, so a repair names what it fixes.
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Severity    string `json:"severity"`
	Count       int64  `json:"count"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	// Table names where the problem is, when it is in one table.
	Table string `json:"table,omitempty"`
	// Repair is one of the Repair* kinds, or empty when the problem is reported only.
	Repair string `json:"repair,omitempty"`
	// Details holds up to a few raw lines, such as SQLite's own messages, for a bug report.
	Details []string `json:"details,omitempty"`
}

// IntegrityReport is the result of one check.
type IntegrityReport struct {
	CheckedAt  string             `json:"checked_at"`
	Mode       string             `json:"mode"` // quick or full
	OK         bool               `json:"ok"`
	DurationMS int64              `json:"duration_ms"`
	Problems   []IntegrityProblem `json:"problems"`
}

// IntegrityOptions tune a check. Full runs PRAGMA integrity_check, which reads every index entry;
// otherwise quick_check, which skips that and suits a check at startup.
type IntegrityOptions struct {
	Full bool
}

const maxDetails = 5

// CheckIntegrity runs every check and returns the report. It only reads.
func (s *Store) CheckIntegrity(ctx context.Context, opt IntegrityOptions) (IntegrityReport, error) {
	start := time.Now()
	report := IntegrityReport{Mode: "quick", Problems: []IntegrityProblem{}}
	if opt.Full {
		report.Mode = "full"
	}
	add := func(p *IntegrityProblem) {
		if p != nil && p.Count > 0 {
			report.Problems = append(report.Problems, *p)
		}
	}

	p, err := s.checkSQLite(ctx, opt.Full)
	if err != nil {
		return report, err
	}
	add(p)
	refs, err := s.checkForeignKeys(ctx)
	if err != nil {
		return report, err
	}
	for i := range refs {
		add(&refs[i])
	}
	for _, check := range []func(context.Context) (*IntegrityProblem, error){
		s.checkOrphanDrafts, s.checkListingIndex, s.checkUnknownSettings,
	} {
		p, err := check(ctx)
		if err != nil {
			return report, err
		}
		add(p)
	}

	rank := map[string]int{SeverityError: 0, SeverityWarning: 1, SeverityInfo: 2}
	sort.SliceStable(report.Problems, func(i, j int) bool {
		return rank[report.Problems[i].Severity] < rank[report.Problems[j].Severity]
	})
	report.OK = len(report.Problems) == 0
	report.CheckedAt = time.Now().UTC().Format(stampLayout)
	report.DurationMS = time.Since(start).Milliseconds()
	return report, nil
}

// checkSQLite asks SQLite whether the file's pages and indexes are sound.
func (s *Store) checkSQLite(ctx context.Context, full bool) (*IntegrityProblem, error) {
	pragma := "PRAGMA quick_check(100)"
	if full {
		pragma = "PRAGMA integrity_check(100)"
	}
	lines, err := s.strings(ctx, pragma)
	if err != nil {
		// A file so damaged that the check cannot run is the worst finding, not a failed request.
		lines = []string{err.Error()}
	}
	if len(lines) == 1 && lines[0] == "ok" {
		return nil, nil
	}
	return &IntegrityProblem{
		ID:       "sqlite_integrity",
		Kind:     "sqlite_integrity",
		Severity: SeverityError,
		Count:    int64(len(lines)),
		Title:    "The database file is damaged",
		Explanation: "SQLite found damage inside the database file, which usually comes from a disk error or a crash while saving. " +
			"Fistbump cannot repair this safely. Export your data from Settings > Data and privacy now, then restore it from a backup or start over.",
		Details: first(lines, maxDetails),
	}, nil
}

// fkRule is one foreign key of one table, as pragma_foreign_key_list describes it.
type fkRule struct {
	table, from, parent, to, onDelete string
	notNull                           bool
}

// fkRules returns the foreign keys of table keyed by the id foreign_key_check reports. A key over
// more than one column is left out; none of the schema's keys is one.
func (s *Store) fkRules(ctx context.Context, table string) (map[int]fkRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, seq, "table", "from", COALESCE("to", ''), on_delete FROM pragma_foreign_key_list(?)`, table)
	if err != nil {
		return nil, fmt.Errorf("foreign keys of %s: %w", table, err)
	}
	defer rows.Close()
	out := map[int]fkRule{}
	multi := map[int]bool{}
	for rows.Next() {
		var id, seq int
		var r fkRule
		if err := rows.Scan(&id, &seq, &r.parent, &r.from, &r.to, &r.onDelete); err != nil {
			return nil, err
		}
		if seq > 0 {
			multi[id] = true
		}
		r.table = table
		out[id] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id := range multi {
		delete(out, id)
	}
	for id, r := range out {
		var notNull int
		if err := s.db.QueryRowContext(ctx, `SELECT "notnull" FROM pragma_table_info(?) WHERE name = ?`, table, r.from).Scan(&notNull); err != nil {
			return nil, fmt.Errorf("column %s.%s: %w", table, r.from, err)
		}
		r.notNull = notNull == 1
		out[id] = r
	}
	return out, nil
}

// checkForeignKeys groups PRAGMA foreign_key_check by table and key, and names what each group means
// under the schema's delete rule (docs/schema.md, "Delete behavior").
func (s *Store) checkForeignKeys(ctx context.Context) ([]IntegrityProblem, error) {
	rows, err := s.db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return nil, fmt.Errorf("foreign key check: %w", err)
	}
	type key struct {
		table string
		fkid  int
	}
	counts := map[key]int64{}
	var order []key
	for rows.Next() {
		var table, parent string
		var rowid sql.NullInt64
		var fkid int
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			rows.Close()
			return nil, err
		}
		k := key{table, fkid}
		if counts[k] == 0 {
			order = append(order, k)
		}
		counts[k]++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var out []IntegrityProblem
	rules := map[string]map[int]fkRule{}
	for _, k := range order {
		if rules[k.table] == nil {
			r, err := s.fkRules(ctx, k.table)
			if err != nil {
				return nil, err
			}
			rules[k.table] = r
		}
		r, ok := rules[k.table][k.fkid]
		if !ok {
			continue
		}
		out = append(out, describeDangling(r, counts[k]))
	}
	return out, nil
}

// fkProblemID is the stable id of a dangling-reference problem.
func fkProblemID(r fkRule) string {
	return "fk:" + r.table + "." + r.from + ">" + r.parent
}

func describeDangling(r fkRule, n int64) IntegrityProblem {
	p := IntegrityProblem{
		ID:      fkProblemID(r),
		Kind:    "dangling_reference",
		Count:   n,
		Table:   r.table,
		Details: []string{fmt.Sprintf("%s.%s references %s, rule %s", r.table, r.from, r.parent, r.onDelete)},
	}
	switch {
	case r.table == "applications" && r.from == "job_id":
		// RESTRICT: the job should never have gone while the application stood. The application is
		// the person's own record, so nothing is removed for them.
		p.Kind = "missing_job"
		p.Severity = SeverityError
		p.Title = "Applications whose job is missing"
		p.Explanation = "These Tracker applications point at a saved job that no longer exists, which the database should have prevented. " +
			"They stay in the Tracker, but cannot open their job. Fistbump does not remove them: export your data first, then delete or re-create each one yourself."
	case strings.EqualFold(r.onDelete, "SET NULL") && !r.notNull:
		p.Severity = SeverityWarning
		p.Repair = RepairNullRef
		p.Title = "Links to records that were deleted"
		p.Explanation = "Some rows still link to a record that was deleted. When that record went, the link should have been cleared. " +
			"Repair clears these links; the rows themselves are kept."
	case strings.EqualFold(r.onDelete, "CASCADE"):
		p.Severity = SeverityWarning
		p.Repair = RepairDropOrphans
		p.Title = "Leftover rows of deleted records"
		p.Explanation = "Some rows belong to a record that was deleted. They should have been deleted with it, and nothing in the app can show them now. " +
			"Repair removes them."
	default:
		p.Severity = SeverityError
		p.Title = "Rows that point at missing records"
		p.Explanation = "Some rows point at a record that does not exist, and the schema gives no safe way to fix that automatically. " +
			"Export your data from Settings > Data and privacy and report the problem."
	}
	return p
}

// checkOrphanDrafts finds cover letters, answers and prep sheets of a job that was deleted.
// application_drafts has no declared foreign key, so foreign_key_check cannot see them.
func (s *Store) checkOrphanDrafts(ctx context.Context) (*IntegrityProblem, error) {
	var n int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM application_drafts
		WHERE job_id NOT IN (SELECT id FROM jobs)`).Scan(&n); err != nil {
		return nil, fmt.Errorf("orphan drafts: %w", err)
	}
	return &IntegrityProblem{
		ID:       "orphan_drafts",
		Kind:     "orphan_rows",
		Severity: SeverityWarning,
		Count:    n,
		Table:    "application_drafts",
		Repair:   RepairDropOrphans,
		Title:    "Drafts of deleted jobs",
		Explanation: "Cover letters, answers or interview prep remain for jobs that were deleted. Nothing in the app can open them. " +
			"Repair removes them; export your data first if you want to keep their text.",
	}, nil
}

// checkListingIndex compares the FTS5 listing index with catalog_listings, and asks FTS5 itself
// whether its structure is sound.
func (s *Store) checkListingIndex(ctx context.Context) (*IntegrityProblem, error) {
	var stale int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM listing_index
		WHERE CAST(listing_id AS INTEGER) NOT IN (SELECT id FROM catalog_listings)`).Scan(&stale); err != nil {
		return nil, fmt.Errorf("listing index drift: %w", err)
	}
	var details []string
	var broken int64
	if _, err := s.db.ExecContext(ctx, `INSERT INTO listing_index(listing_index) VALUES('integrity-check')`); err != nil {
		broken = 1
		details = append(details, err.Error())
	}
	n := stale + broken
	if n == 0 {
		return nil, nil
	}
	return &IntegrityProblem{
		ID:       "listing_index",
		Kind:     "index_drift",
		Severity: SeverityInfo,
		Count:    n,
		Table:    "listing_index",
		Repair:   RepairRebuildIndex,
		Title:    "The search index is out of date",
		Explanation: "The index that widens searches with listings this computer already knows has entries for listings that are gone, or is damaged. " +
			"It is built from your listings, so rebuilding it loses nothing.",
		Details: details,
	}, nil
}

// checkUnknownSettings finds settings rows outside the allow-list. No build reads them, and an export
// would carry them along.
func (s *Store) checkUnknownSettings(ctx context.Context) (*IntegrityProblem, error) {
	keys, err := s.unknownSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &IntegrityProblem{
		ID:       "unknown_settings",
		Kind:     "unknown_settings",
		Severity: SeverityInfo,
		Count:    int64(len(keys)),
		Table:    "settings",
		Repair:   RepairDropSettings,
		Title:    "Settings this version does not know",
		Explanation: "Some saved settings are not ones this version of Fistbump uses, most likely left by an older or experimental build. " +
			"They have no effect. Repair removes them.",
		Details: first(keys, maxDetails),
	}, nil
}

func (s *Store) unknownSettings(ctx context.Context) ([]string, error) {
	keys, err := s.strings(ctx, `SELECT key FROM settings ORDER BY key`)
	if err != nil {
		return nil, fmt.Errorf("settings keys: %w", err)
	}
	var out []string
	for _, k := range keys {
		if _, ok := knownSettings[k]; !ok {
			out = append(out, k)
		}
	}
	return out, nil
}

// RepairResult says what one repair changed.
type RepairResult struct {
	ProblemID string `json:"problem_id"`
	Repair    string `json:"repair"`
	Changed   int64  `json:"changed"`
}

// RepairIntegrity fixes one problem by its id, after checking again that it is there. Only the safe
// kinds are repaired; anything else is ErrNoRepair. listingDays is how many days of listings the
// rebuilt index keeps. The caller takes the safety backup first.
func (s *Store) RepairIntegrity(ctx context.Context, problemID string, listingDays int) (RepairResult, error) {
	report, err := s.CheckIntegrity(ctx, IntegrityOptions{})
	if err != nil {
		return RepairResult{}, err
	}
	var found *IntegrityProblem
	for i := range report.Problems {
		if report.Problems[i].ID == problemID {
			found = &report.Problems[i]
		}
	}
	if found == nil || found.Repair == "" {
		return RepairResult{}, ErrNoRepair
	}
	res := RepairResult{ProblemID: problemID, Repair: found.Repair}

	switch {
	case found.Repair == RepairRebuildIndex:
		err = s.WithTx(ctx, func(tx *Store) error {
			// Forgetting the last sync makes EnsureListingIndex rebuild from the catalog.
			if _, err := tx.db.ExecContext(ctx, `DELETE FROM listing_index_sync`); err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO listing_index(listing_index) VALUES('rebuild')`); err != nil {
				return err
			}
			_, err := tx.EnsureListingIndex(ctx, listingDays)
			return err
		})
		res.Changed = found.Count
	case found.Repair == RepairDropSettings:
		err = s.WithTx(ctx, func(tx *Store) error {
			keys, err := tx.unknownSettings(ctx)
			if err != nil {
				return err
			}
			for _, k := range keys {
				r, err := tx.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, k)
				if err != nil {
					return err
				}
				n, _ := r.RowsAffected()
				res.Changed += n
			}
			return nil
		})
	case problemID == "orphan_drafts":
		var r sql.Result
		r, err = s.db.ExecContext(ctx, `DELETE FROM application_drafts WHERE job_id NOT IN (SELECT id FROM jobs)`)
		if err == nil {
			res.Changed, _ = r.RowsAffected()
		}
	case strings.HasPrefix(problemID, "fk:"):
		res.Changed, err = s.repairDangling(ctx, found)
	default:
		return RepairResult{}, ErrNoRepair
	}
	if err != nil {
		return res, fmt.Errorf("repair %s: %w", problemID, mapErr(err))
	}
	return res, nil
}

// repairDangling clears or removes the rows of one dangling-reference problem. The table, column and
// parent come from SQLite's own schema (pragma_foreign_key_list), never from the request: the id is only
// matched against the problems the check found.
func (s *Store) repairDangling(ctx context.Context, p *IntegrityProblem) (int64, error) {
	rules, err := s.fkRules(ctx, p.Table)
	if err != nil {
		return 0, err
	}
	var rule *fkRule
	for _, r := range rules {
		if fkProblemID(r) == p.ID {
			r := r
			rule = &r
		}
	}
	if rule == nil {
		return 0, ErrNoRepair
	}
	to := rule.to
	if to == "" {
		to = "rowid"
	}
	missing := fmt.Sprintf(`%s IS NOT NULL AND %s NOT IN (SELECT %s FROM %s)`,
		quoteIdent(rule.from), quoteIdent(rule.from), quoteIdent(to), quoteIdent(rule.parent))
	var q string
	switch p.Repair {
	case RepairNullRef:
		q = fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %s`, quoteIdent(rule.table), quoteIdent(rule.from), missing)
	case RepairDropOrphans:
		q = fmt.Sprintf(`DELETE FROM %s WHERE %s`, quoteIdent(rule.table), missing)
	default:
		return 0, ErrNoRepair
	}
	r, err := s.db.ExecContext(ctx, q)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

// BackupTo writes a consistent copy of the whole database to file with VACUUM INTO, which reads one
// snapshot and works while the app keeps running. file must not exist yet.
func (s *Store) BackupTo(ctx context.Context, file string) error {
	if _, inTx := s.db.(*sql.Tx); inTx {
		return fmt.Errorf("backup cannot run inside a transaction")
	}
	if _, err := s.root.ExecContext(ctx, `VACUUM INTO ?`, file); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}

func (s *Store) strings(ctx context.Context, query string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func first(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}
