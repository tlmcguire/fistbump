package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// Item 70: the database integrity check and guided self-repair. The check runs at startup when the
// last one is more than a day old, and on request from Settings > Data and privacy. The last result is
// kept in a file beside the database, not in it, so the record of a damaged database survives the damage.
// A repair is its own request, names one problem the check found, and runs only after a safety backup
// of the whole database has been written.

const (
	// integrityEvery is how often the startup check runs at most.
	integrityEvery = 24 * time.Hour
	// integrityKeep is how many safety backups are kept; older ones are removed after a new one is made.
	integrityKeep = 3
	integrityDir  = "integrity"
	integrityLast = "last-check.json"
	backupDir     = "backups"
	backupPrefix  = "before-repair-"
)

// integrityState is the answer of GET /v1/integrity.
type integrityState struct {
	Report      *store.IntegrityReport `json:"report"`
	NextCheckAt string                 `json:"next_check_at,omitempty"`
	Backups     []string               `json:"backups"`
}

func (s *Server) integrityFile() string {
	return filepath.Join(s.dataDir, integrityDir, integrityLast)
}

// lastIntegrity reads the last saved report, or nil when there is none or it cannot be read.
func (s *Server) lastIntegrity() *store.IntegrityReport {
	if s.dataDir == "" {
		return nil
	}
	body, err := os.ReadFile(s.integrityFile())
	if err != nil {
		return nil
	}
	var report store.IntegrityReport
	if json.Unmarshal(body, &report) != nil || report.CheckedAt == "" {
		return nil
	}
	return &report
}

// saveIntegrity writes report atomically: a temporary file renamed over the last one.
func (s *Server) saveIntegrity(report store.IntegrityReport) error {
	if s.dataDir == "" {
		return nil
	}
	dir := filepath.Join(s.dataDir, integrityDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "check-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.integrityFile())
}

// runIntegrity checks the database and records the result. The lock keeps a check from running
// beside a repair.
func (s *Server) runIntegrity(ctx context.Context, full bool) (store.IntegrityReport, error) {
	s.integrityMu.Lock()
	defer s.integrityMu.Unlock()
	report, err := s.store.CheckIntegrity(ctx, store.IntegrityOptions{Full: full})
	if err != nil {
		return report, err
	}
	if err := s.saveIntegrity(report); err != nil {
		slog.Warn("saving the integrity report", "error", err)
	}
	return report, nil
}

// integrityDue reports whether the last check is older than integrityEvery, or missing.
func integrityDue(last *store.IntegrityReport, now time.Time) bool {
	if last == nil {
		return true
	}
	at, err := time.Parse(time.RFC3339, last.CheckedAt)
	return err != nil || now.Sub(at) >= integrityEvery
}

// RunIntegrityCheck runs the quick check at startup when it is due, then looks again every hour so an
// app left open still checks once a day. It returns when ctx is canceled.
func (s *Server) RunIntegrityCheck(ctx context.Context) {
	check := func() {
		if !integrityDue(s.lastIntegrity(), time.Now()) {
			return
		}
		report, err := s.runIntegrity(ctx, false)
		if err != nil {
			if ctx.Err() == nil {
				slog.Warn("checking the database", "error", err)
			}
			return
		}
		if report.OK {
			slog.Info("database check: no problems", "ms", report.DurationMS)
			return
		}
		for _, p := range report.Problems {
			slog.Warn("database check found a problem", "problem", p.ID, "severity", p.Severity, "count", p.Count)
		}
	}
	check()
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			check()
		}
	}
}

// integrityGet handles GET /v1/integrity: the last result, when the next automatic check is due, and
// the safety backups on disk.
func (s *Server) integrityGet(w http.ResponseWriter, r *http.Request) error {
	state := integrityState{Report: s.lastIntegrity(), Backups: s.integrityBackups()}
	if state.Report != nil {
		if at, err := time.Parse(time.RFC3339, state.Report.CheckedAt); err == nil {
			state.NextCheckAt = at.Add(integrityEvery).UTC().Format(time.RFC3339)
		}
	}
	writeJSON(w, http.StatusOK, state)
	return nil
}

// integrityCheck handles POST /v1/integrity/check. The body is optional; {"full": false} runs the
// quick check. It only reads, so it needs no confirmation.
func (s *Server) integrityCheck(w http.ResponseWriter, r *http.Request) error {
	body := struct {
		Full *bool `json:"full"`
	}{}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &body); err != nil {
			return err
		}
	}
	full := body.Full == nil || *body.Full
	report, err := s.runIntegrity(r.Context(), full)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, report)
	return nil
}

// integrityRepairResult is the answer of POST /v1/integrity/repair.
type integrityRepairResult struct {
	Repair store.RepairResult    `json:"repair"`
	Backup string                `json:"backup"`
	Report store.IntegrityReport `json:"report"`
}

// integrityRepair handles POST /v1/integrity/repair {problem_id, confirm: true}. It writes a safety
// backup of the whole database, repairs the one problem, then checks again and records that result.
// Without confirm, or without a place for the backup, nothing changes.
func (s *Server) integrityRepair(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ProblemID string `json:"problem_id"`
		Confirm   bool   `json:"confirm"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	body.ProblemID = strings.TrimSpace(body.ProblemID)
	if body.ProblemID == "" {
		return validationError("problem_id", "problem_id is required")
	}
	if !body.Confirm {
		return validationError("confirm", "A repair changes the database; send confirm: true after asking")
	}
	if s.dataDir == "" {
		return unavailable("There is no data folder for the safety backup, so nothing was repaired")
	}

	ctx := r.Context()
	s.integrityMu.Lock()
	defer s.integrityMu.Unlock()

	// Look first, so a stale or unknown id costs no backup.
	before, err := s.store.CheckIntegrity(ctx, store.IntegrityOptions{})
	if err != nil {
		return err
	}
	repairable := false
	for _, p := range before.Problems {
		repairable = repairable || (p.ID == body.ProblemID && p.Repair != "")
	}
	if !repairable {
		return notFound("That problem has no safe repair, or it is no longer there. Check again.")
	}

	backup, err := s.integrityBackup(ctx)
	if err != nil {
		return unavailable("The safety backup could not be written, so nothing was repaired: " + err.Error())
	}
	result, err := s.store.RepairIntegrity(ctx, body.ProblemID, listingIndexDays)
	if errors.Is(err, store.ErrNoRepair) {
		return notFound("That problem has no safe repair, or it is no longer there. Check again.")
	}
	if err != nil {
		return err
	}
	slog.Info("database repair", "problem", result.ProblemID, "repair", result.Repair, "changed", result.Changed, "backup", backup)

	after, err := s.store.CheckIntegrity(ctx, store.IntegrityOptions{Full: true})
	if err != nil {
		return err
	}
	if err := s.saveIntegrity(after); err != nil {
		slog.Warn("saving the integrity report", "error", err)
	}
	writeJSON(w, http.StatusOK, integrityRepairResult{Repair: result, Backup: backup, Report: after})
	return nil
}

// integrityBackup writes a full copy of the database to backups/ and keeps the newest integrityKeep.
func (s *Server) integrityBackup(ctx context.Context) (string, error) {
	dir := filepath.Join(s.dataDir, backupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	file := filepath.Join(dir, backupPrefix+stamp+".db")
	for n := 2; ; n++ {
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			break
		}
		file = filepath.Join(dir, fmt.Sprintf("%s%s-%d.db", backupPrefix, stamp, n))
	}
	if err := s.store.BackupTo(ctx, file); err != nil {
		return "", err
	}
	backups := s.integrityBackups()
	for len(backups) > integrityKeep {
		os.Remove(backups[len(backups)-1])
		backups = backups[:len(backups)-1]
	}
	return file, nil
}

// integrityBackups lists the safety backups, newest first.
func (s *Server) integrityBackups() []string {
	out := []string{}
	if s.dataDir == "" {
		return out
	}
	matches, _ := filepath.Glob(filepath.Join(s.dataDir, backupDir, backupPrefix+"*.db"))
	type entry struct {
		path string
		mod  time.Time
	}
	var list []entry
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil {
			list = append(list, entry{m, info.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].mod.Equal(list[j].mod) {
			return list[i].path > list[j].path
		}
		return list[i].mod.After(list[j].mod)
	})
	for _, e := range list {
		out = append(out, e.path)
	}
	return out
}
