package api

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
)

// CacheClearer is a cache the storage route can empty: the Greenhouse cache and the logo cache.
type CacheClearer interface {
	Clear() error
}

// builtTargets are the cleanup targets that are built. Anything else is a validation error.
var builtTargets = map[string]bool{
	"cache":             true,
	"partial_downloads": true,
	"old_jobs":          true,
	"trash":             true,
	"unused_models":     true,
	"embedding_cache":   true, // item 59: each cache on its own
	"listing_index":     true,
}

// Database files: the database and SQLite's write-ahead log and shared-memory files beside it.
var dbFiles = []string{"fistbump.db", "fistbump.db-wal", "fistbump.db-shm"}

type storageReport struct {
	DataDir               string `json:"data_dir"`
	DBBytes               int64  `json:"db_bytes"`
	ModelsBytes           int64  `json:"models_bytes"`
	CacheBytes            int64  `json:"cache_bytes"`
	PartialDownloadsBytes int64  `json:"partial_downloads_bytes"`
	JobCount              int    `json:"job_count"`
	TotalBytes            int64  `json:"total_bytes"`
	// Categories splits the space by what it holds (item 59): real pages used in the database (SQLite's dbstat)
	// and real file sizes for the models. Cleanup names the target that clears a category, or is empty when
	// the category is your data and is never cleaned.
	Categories []storageCategory `json:"categories"`
}

type storageCategory struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Bytes   int64  `json:"bytes"`
	Cleanup string `json:"cleanup"`
	Note    string `json:"note"`
}

// tableCategory names the storage category a database table (or one of its indexes or FTS shadow tables) is in.
func tableCategory(table string) string {
	switch {
	case table == "embedding_cache":
		return "embedding_cache"
	case strings.HasPrefix(table, "listing_index"):
		return "listing_index"
	case table == "greenhouse_listing_cache" || table == "greenhouse_description_cache" || table == "logo_cache":
		return "search_cache"
	case table == "tailored_resumes":
		return "tailored_resumes"
	}
	return "records"
}

// categories measures each category. Database sizes are the pages each table and index really uses, read from
// dbstat, so they match what the file holds; if dbstat is unavailable the database categories are left out.
func (s *Server) categories(r *http.Request, report storageReport) []storageCategory {
	out := []storageCategory{{ID: "models", Label: "Local models", Bytes: report.ModelsBytes, Cleanup: "unused_models",
		Note: "Downloaded models. The one in use is never removed."}}
	owner := map[string]string{} // index or table name -> its table
	rows, err := s.db.QueryContext(r.Context(), `SELECT name, tbl_name FROM sqlite_master`)
	if err != nil {
		return out
	}
	for rows.Next() {
		var name, table string
		if rows.Scan(&name, &table) == nil {
			owner[name] = table
		}
	}
	rows.Close()
	stat, err := s.db.QueryContext(r.Context(), `SELECT name, SUM(pgsize) FROM dbstat GROUP BY name`)
	if err != nil {
		return out
	}
	defer stat.Close()
	sums := map[string]int64{}
	for stat.Next() {
		var name string
		var bytes int64
		if stat.Scan(&name, &bytes) != nil {
			continue
		}
		table := owner[name]
		if table == "" {
			table = name // an FTS shadow table is its own table
		}
		sums[tableCategory(table)] += bytes
	}
	return append(out,
		storageCategory{ID: "embedding_cache", Label: "Embedding cache", Bytes: sums["embedding_cache"], Cleanup: "embedding_cache",
			Note: "Text vectors kept so matching is fast. They are rebuilt when needed."},
		storageCategory{ID: "listing_index", Label: "Listing index", Bytes: sums["listing_index"], Cleanup: "listing_index",
			Note: "A search index over the job catalog. It is rebuilt on the next search."},
		storageCategory{ID: "search_cache", Label: "Search cache", Bytes: sums["search_cache"], Cleanup: "cache",
			Note: "Board listings, descriptions and logos kept for a day."},
		storageCategory{ID: "tailored_resumes", Label: "Tailored resumes", Bytes: sums["tailored_resumes"],
			Note: "Your work. Cleanup never removes it."},
		storageCategory{ID: "records", Label: "Everything else in the database", Bytes: sums["records"],
			Note: "Jobs, applications, resumes, drafts and settings. Cleanup never removes your applications or resumes."})
}

// storage handles GET /v1/storage: how much space the app uses and where.
func (s *Server) storage(w http.ResponseWriter, r *http.Request) error {
	report, err := s.measure(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, report)
	return nil
}

func (s *Server) measure(r *http.Request) (storageReport, error) {
	report := storageReport{DataDir: s.dataDir}
	for _, name := range dbFiles {
		report.DBBytes += fileSize(filepath.Join(s.dataDir, name))
	}
	models := filepath.Join(s.dataDir, "models")
	report.ModelsBytes = dirSize(models, func(string) bool { return true })
	report.PartialDownloadsBytes = dirSize(models, isPartial)

	// The caches live in the database, so their size is the size of what they hold.
	err := s.db.QueryRowContext(r.Context(), `SELECT
		(SELECT COALESCE(SUM(LENGTH(jobs) + LENGTH(board) + LENGTH(etag)), 0) FROM greenhouse_listing_cache) +
		(SELECT COALESCE(SUM(LENGTH(posting) + LENGTH(board) + LENGTH(job_id)), 0) FROM greenhouse_description_cache) +
		(SELECT COALESCE(SUM(COALESCE(LENGTH(data), 0) + LENGTH(host)), 0) FROM logo_cache) +
		(SELECT COALESCE(SUM(LENGTH(vector)), 0) FROM embedding_cache)`).Scan(&report.CacheBytes)
	if err != nil {
		return report, err
	}
	if err := s.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM jobs`).Scan(&report.JobCount); err != nil {
		return report, err
	}
	report.TotalBytes = report.DBBytes + report.ModelsBytes
	report.Categories = s.categories(r, report)
	return report, nil
}

// storageCleanup handles POST /v1/storage/cleanup. With dry_run it only reports what would be freed.
func (s *Server) storageCleanup(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var body struct {
		Targets       []string `json:"targets"`
		OlderThanDays *int     `json:"older_than_days"`
		DryRun        bool     `json:"dry_run"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil && err != io.EOF {
		return bodyError(err)
	}
	if len(body.Targets) == 0 {
		return validationFailed("Choose what to clean up")
	}
	if body.OlderThanDays != nil && *body.OlderThanDays < 1 {
		return validationFailed("Older than days must be at least 1")
	}
	for _, t := range body.Targets {
		if !builtTargets[t] {
			return validationFailed("Unknown cleanup target")
		}
	}

	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		return err
	}
	before, err := s.measure(r)
	if err != nil {
		return err
	}
	result := struct {
		FreedBytes int64          `json:"freed_bytes"`
		Removed    map[string]int `json:"removed"`
		DryRun     bool           `json:"dry_run"`
	}{Removed: map[string]int{"files": 0}, DryRun: body.DryRun}

	// The days each job target uses: the request overrides the setting for both of them.
	oldDays := settingInt(settings, "jobs.retention_days", 30)
	trashDays := settingInt(settings, "jobs.trash_days", 7)
	if body.OlderThanDays != nil {
		oldDays, trashDays = *body.OlderThanDays, *body.OlderThanDays
	}
	selected, _ := settings["ai.selected_model"].(string)
	removedAny := false

	for _, t := range body.Targets {
		switch t {
		case "cache":
			result.FreedBytes += before.CacheBytes
			if before.CacheBytes > 0 {
				removedAny = true
			}
			if body.DryRun {
				continue
			}
			for _, c := range s.caches {
				if err := c.Clear(); err != nil {
					return err
				}
			}
			if _, err := s.db.ExecContext(r.Context(), `DELETE FROM embedding_cache`); err != nil {
				return err
			}
		case "embedding_cache", "listing_index":
			freed := categoryBytes(before.Categories, t)
			result.FreedBytes += freed
			if freed > 0 {
				removedAny = true
			}
			if body.DryRun {
				continue
			}
			if t == "embedding_cache" {
				_, err = s.store.EmbeddingClear(r.Context())
			} else {
				err = s.store.ClearListingIndex(r.Context())
			}
			if err != nil {
				return err
			}
		case "partial_downloads":
			files := partialFiles(filepath.Join(s.dataDir, "models"))
			result.Removed["files"] += len(files)
			result.FreedBytes += before.PartialDownloadsBytes
			if len(files) > 0 {
				removedAny = true
			}
			if body.DryRun {
				continue
			}
			for _, f := range files {
				os.Remove(f)
			}
		case "old_jobs":
			n, err := s.store.OldJobs(r.Context(), oldDays, body.DryRun)
			if err != nil {
				return err
			}
			result.Removed["old_jobs"] += int(n)
			if n > 0 {
				removedAny = true
			}
		case "trash":
			n, err := s.store.TrashedJobs(r.Context(), trashDays, body.DryRun)
			if err != nil {
				return err
			}
			result.Removed["trash"] += int(n)
			if n > 0 {
				removedAny = true
			}
		case "unused_models":
			files, size := unusedModelFiles(s.dataDir, selected)
			result.Removed["files"] += len(files)
			result.FreedBytes += size
			if len(files) > 0 {
				removedAny = true
			}
			if body.DryRun {
				continue
			}
			for _, f := range files {
				os.Remove(f)
			}
		}
	}
	if !body.DryRun {
		// Item 24: safety net for search_seen. Deleting a saved search cascades its
		// rows away, but cleanup also sweeps any orphan an older database left behind.
		if _, err := s.store.PurgeOrphanSearchSeen(r.Context()); err != nil {
			return err
		}
		// Item 68: lifecycle rows no search has seen for a year carry no signal.
		if _, err := s.store.PurgeOldPostingLifecycle(r.Context(), time.Now().AddDate(-1, 0, 0)); err != nil {
			return err
		}
	}
	if !body.DryRun && removedAny {
		// Emptied tables and deleted rows leave free pages in the file; VACUUM gives them back
		// to the disk. It runs outside any transaction, because SQLite refuses it inside one.
		if err := s.store.Vacuum(r.Context()); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, result)
	return nil
}

// settingInt reads an integer setting, falling back to def when it is missing or not a number.
func settingInt(settings map[string]any, key string, def int) int {
	n, _ := settings[key].(int)
	if n < 1 {
		return def
	}
	return n
}

// unusedModelFiles lists the model files in the data dir that belong to a catalog entry other
// than the selected model, and the space they take. The selected model is never removed, and a
// model that is not downloaded is not reported.
func unusedModelFiles(dataDir, selected string) ([]string, int64) {
	keep := ""
	if m, ok := ai.FindModel(selected); ok {
		keep = m.Path(dataDir)
	}
	var files []string
	var size int64
	for _, m := range ai.Catalog() {
		path := m.Path(dataDir)
		if path == keep {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, path)
		size += info.Size()
	}
	return files, size
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

func isPartial(path string) bool { return strings.HasSuffix(path, ".part") }

// dirSize adds up the files under dir that match keep. A missing dir is empty.
func dirSize(dir string, keep func(string) bool) int64 {
	var total int64
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !keep(path) {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func partialFiles(dir string) []string {
	var out []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isPartial(path) {
			out = append(out, path)
		}
		return nil
	})
	return out
}

// categoryBytes is the measured size of the category a cleanup target clears.
func categoryBytes(cats []storageCategory, id string) int64 {
	for _, c := range cats {
		if c.ID == id {
			return c.Bytes
		}
	}
	return 0
}
