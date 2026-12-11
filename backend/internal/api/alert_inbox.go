package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/store"
)

const alertFolder = "job-alerts"

type alertFile struct {
	size int64
	mod  time.Time
}

func (s *Server) RunJobAlertInbox(ctx context.Context) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	files := make(map[string]alertFile)
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			settings, err := s.store.GetSettings(ctx)
			if err == nil && settings["discovery.alert_inbox"] == "on" {
				s.scanJobAlertInbox(ctx, files)
			}
		}
	}
}

func (s *Server) scanJobAlertInbox(ctx context.Context, scanned map[string]alertFile) {
	if s.dataDir == "" {
		return
	}
	root, err := os.OpenRoot(s.dataDir)
	if err != nil {
		return
	}
	defer root.Close()
	if err := root.Mkdir(alertFolder, 0700); err != nil && !os.IsExist(err) {
		return
	}
	info, err := root.Lstat(alertFolder)
	if err != nil || !info.IsDir() {
		return
	}
	folder, err := root.OpenRoot(alertFolder)
	if err != nil {
		return
	}
	defer folder.Close()
	entries, err := fs.ReadDir(folder.FS(), ".")
	if err != nil {
		return
	}
	names := make(map[string]bool, len(entries))
	work := 0
	for _, entry := range entries {
		name := entry.Name()
		names[name] = true
		if ctx.Err() != nil {
			return
		}
		if work >= 20 || !strings.HasSuffix(strings.ToLower(name), ".eml") || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		stamp := alertFile{size: info.Size(), mod: info.ModTime()}
		if stamp == scanned[name] || info.Size() > maxBody || info.Size() == 0 {
			continue
		}
		work++
		file, err := folder.Open(name)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(file, maxBody+1))
		file.Close()
		if err != nil || len(data) > maxBody {
			continue
		}
		links, err := previewAlertEmail(string(data))
		if err != nil {
			// Revisit the file if the user fixes or replaces it.
			scanned[name] = stamp
			continue
		}
		items := make([]store.AlertInboxJob, 0, len(links))
		for _, link := range links {
			items = append(items, store.AlertInboxJob{Source: link.Source, ListingURL: link.ListingURL})
		}
		digest := sha256.Sum256(data)
		if err := s.store.RecordAlertMessage(ctx, hex.EncodeToString(digest[:]), items); err == nil {
			scanned[name] = stamp
		}
	}
	for name := range scanned {
		if !names[name] {
			delete(scanned, name)
		}
	}
}

func (s *Server) listJobAlertInbox(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		BeforeID int64 `json:"before_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.BeforeID < 0 {
		return validationError("before_id", "Use the next inbox cursor returned by the previous page.")
	}
	rows, err := s.store.AlertInboxJobs(r.Context(), body.BeforeID)
	if err != nil {
		return storeError(err, "Job alerts")
	}
	var next int64
	if len(rows) > 50 {
		rows = rows[:50]
		next = rows[49].ID
	}
	writeJSON(w, http.StatusOK, struct {
		Listings []store.AlertInboxJob `json:"listings"`
		NextID   int64                 `json:"next_before_id,omitempty"`
	}{rows, next})
	return nil
}

func (s *Server) dismissJobAlert(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DismissAlertInboxJob(r.Context(), id); err != nil {
		return storeError(err, "Job alert")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
