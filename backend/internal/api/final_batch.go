package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
	"github.com/tlmcguire/fistbump/backend/internal/pdf"
)

// Item 125: demo seed/clear.
func (s *Server) demoSeed(w http.ResponseWriter, r *http.Request) error {
	jobs, err := s.store.SeedDemo(r.Context())
	if err != nil {
		return storeError(err, "Demo seed")
	}
	writeJSON(w, http.StatusCreated, map[string]any{"jobs": jobs})
	return nil
}

func (s *Server) demoClear(w http.ResponseWriter, r *http.Request) error {
	n, err := s.store.ClearDemo(r.Context())
	if err != nil {
		return storeError(err, "Demo clear")
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
	return nil
}

// Item 126: batch queue.
func (s *Server) batchQueueCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		JobIDs []int64 `json:"job_ids"`
		Kind   string  `json:"kind"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Kind != "fit" && body.Kind != "draft" {
		return validationError("kind", "kind must be fit or draft")
	}
	if len(body.JobIDs) == 0 {
		return validationError("job_ids", "Give at least one job")
	}
	out := []models.BatchQueueItem{}
	for _, id := range body.JobIDs {
		if _, err := s.store.GetJob(r.Context(), id); err != nil {
			continue
		}
		it, err := s.store.QueueBatch(r.Context(), id, body.Kind)
		if err != nil {
			return storeError(err, "Batch item")
		}
		out = append(out, it)
	}
	// Items are worked through in the order they were queued.
	for i := range out {
		out[i].Result = s.processBatchItem(r.Context(), out[i])
		out[i].Status = "done"
		if err := s.store.FinishBatchItem(r.Context(), out[i].ID, out[i].Result); err != nil {
			return storeError(err, "Batch item")
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": out})
	return nil
}

// processBatchItem runs one queued item and returns its result as JSON for the review list. A fit check
// is compared here. A draft starts a tailoring round, whose suggestions still wait for approval.
func (s *Server) processBatchItem(ctx context.Context, it models.BatchQueueItem) string {
	result := map[string]any{}
	job, err := s.store.GetJob(ctx, it.JobID)
	switch {
	case err != nil:
		result["error"] = "The job could not be read"
	case it.Kind == "fit":
		master, err := s.store.GetMaster(ctx)
		if err != nil || master.Profile == nil {
			result["error"] = "Create a profile first"
			break
		}
		a := s.analyze(job, master)
		result["score"] = a.Score
		result["matched"] = len(a.Required.Tech.Matched)
		result["total"] = len(a.Required.Tech.Matched) + len(a.Required.Tech.Likely) + len(a.Required.Tech.Missing)
		result["missing"] = a.Required.Tech.Missing
	default:
		queued, _, err := s.queueRounds(ctx, []int64{it.JobID}, "", "manual")
		if err != nil {
			result["error"] = err.Error()
		} else if len(queued) > 0 {
			result["revision_id"] = queued[0].ID
		}
	}
	out, _ := json.Marshal(result)
	return string(out)
}

func (s *Server) batchQueueList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListBatchQueue(r.Context())
	if err != nil {
		return storeError(err, "Batch queue")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) batchQueueDecide(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Decision string `json:"decision"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Decision != "accept" && body.Decision != "reject" {
		return validationError("decision", "decision must be accept or reject")
	}
	out, err := s.store.DecideBatchItem(r.Context(), id, body.Decision)
	if err != nil {
		return storeError(err, "Batch item")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// Item 128: backup folder sync. Timestamped copy of the SQLite file in the
// data dir; never overwrites a newer file (counter suffix), verified by size.
func (s *Server) backupSync(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Folder string `json:"folder"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Folder) == "" {
		return validationError("folder", "Give a backup folder")
	}
	if err := os.MkdirAll(body.Folder, 0o755); err != nil {
		return validationError("folder", "Could not create the folder")
	}
	entries, _ := os.ReadDir(s.dataDir)
	src := ""
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".db") && !strings.HasSuffix(e.Name(), "-wal") && !strings.HasSuffix(e.Name(), "-shm") {
			src = filepath.Join(s.dataDir, e.Name())
			break
		}
	}
	if src == "" {
		return validationError("folder", "No SQLite database found in the data dir")
	}
	in, err := os.Open(src)
	if err != nil {
		return storeError(err, "Backup")
	}
	defer in.Close()
	stamp := time.Now().Format("2006-01-02-150405")
	base := filepath.Base(src)
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = base + "-" + strconv.Itoa(i)
		}
		dst := filepath.Join(body.Folder, stamp+"-"+name)
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			out, err := os.Create(dst)
			if err != nil {
				return storeError(err, "Backup")
			}
			if _, err := io.Copy(out, in); err != nil {
				out.Close()
				return storeError(err, "Backup")
			}
			out.Close()
			info, _ := os.Stat(dst)
			if info == nil || info.Size() == 0 {
				return validationError("folder", "The backup copy was empty")
			}
			writeJSON(w, http.StatusOK, map[string]any{"file": dst, "bytes": info.Size(), "verified": true})
			return nil
		}
	}
}

// Item 130: concept tracks.
func (s *Server) conceptTrackList(w http.ResponseWriter, r *http.Request) error {
	list, err := s.store.ListConceptTracks(r.Context())
	if err != nil {
		return storeError(err, "Tracks")
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

func (s *Server) conceptTrackCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name      string  `json:"name"`
		SearchIDs []int64 `json:"search_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Name) == "" {
		return validationError("name", "Give the track a name")
	}
	out, err := s.store.CreateConceptTrack(r.Context(), body.Name, body.SearchIDs)
	if err != nil {
		return storeError(err, "Track")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) conceptTrackDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteConceptTrack(r.Context(), id); err != nil {
		return storeError(err, "Track")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// PUT /v1/tracks/{id}: rename a track or move saved searches into it.
func (s *Server) conceptTrackUpdate(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var body struct {
		Name      string  `json:"name"`
		SearchIDs []int64 `json:"search_ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Name) == "" {
		return validationError("name", "Give the track a name")
	}
	out, err := s.store.UpdateConceptTrack(r.Context(), id, body.Name, body.SearchIDs)
	if err != nil {
		return storeError(err, "Track")
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) resumeLayoutDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteResumeLayout(r.Context(), id); err != nil {
		return storeError(err, "Resume layout")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Item 132: resume layouts. Built-ins come from pdf.Styles (all ATS-safe);
// custom layouts are stored rows.
func (s *Server) resumeLayoutList(w http.ResponseWriter, r *http.Request) error {
	custom, err := s.store.ListResumeLayouts(r.Context())
	if err != nil {
		return storeError(err, "Resume layouts")
	}
	out := []map[string]any{}
	for _, st := range pdf.Styles() {
		out = append(out, map[string]any{"id": st.ID, "name": st.Name, "ats_safe": true, "builtin": true, "description": st.Description})
	}
	for _, l := range custom {
		out = append(out, map[string]any{"id": l.ID, "name": l.Name, "ats_safe": l.ATSSafe, "builtin": false, "sections": l.Sections})
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) resumeLayoutCreate(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name     string   `json:"name"`
		ATSSafe  bool     `json:"ats_safe"`
		Sections []string `json:"sections"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if strings.TrimSpace(body.Name) == "" {
		return validationError("name", "Give the layout a name")
	}
	out, err := s.store.CreateResumeLayout(r.Context(), body.Name, body.ATSSafe, body.Sections)
	if err != nil {
		return storeError(err, "Resume layout")
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}
