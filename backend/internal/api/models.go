package api

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
)

// modelEntry is one model in GET /v1/models.
type modelEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Role is "" (or "chat") for generation models and "embedding" for semantic-search models.
	Role            string `json:"role,omitempty"`
	Repo            string `json:"repo"`
	File            string `json:"file"`
	SizeBytes       int64  `json:"size_bytes"`
	MinRAMGB        int    `json:"min_ram_gb"`
	License         string `json:"license"`
	Installed       bool   `json:"installed"`
	FitsThisMachine bool   `json:"fits_this_machine"`
	Selected        bool   `json:"selected"`
	Downloading     bool   `json:"downloading"`
	// Recommended marks the writing model that suits this computer's memory; Reason says why, in plain words.
	// Selecting is still the person's choice: a chosen model is never replaced by the recommendation.
	Recommended bool   `json:"recommended,omitempty"`
	Reason      string `json:"reason,omitempty"`
	ReasonNote  string `json:"reason_note,omitempty"`
}

func (s *Server) selectedModel(r *http.Request) (string, error) {
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return "", err
	}
	id, _ := values["ai.selected_model"].(string)
	return id, nil
}

// embeddingModelSetting is the id the user chose for semantic search, or "" for automatic.
func (s *Server) embeddingModelSetting(r *http.Request) (string, error) {
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return "", err
	}
	id, _ := values["search.embedding_model"].(string)
	return id, nil
}

// activeEmbeddingModel is the id of the embedding model semantic search uses on this computer,
// or "" when none is installed.
func (s *Server) activeEmbeddingModel(r *http.Request) string {
	preferred, err := s.embeddingModelSetting(r)
	if err != nil {
		return ""
	}
	m, ok := ai.EmbeddingModel(s.dataDir, preferred)
	if !ok {
		return ""
	}
	return m.ID
}

// entry describes one catalog model. A writing model is selected when the settings name it;
// an embedding model is selected when it is the active embedding model.
func (s *Server) entry(m ai.Model, selected, activeEmbed string) modelEntry {
	e := s.baseEntry(m, selected, activeEmbed)
	if rec, ok := ai.Recommend(ai.TotalRAM(), ai.FreeRAM(), ai.Catalog()); ok && rec.ModelID == m.ID {
		e.Recommended, e.Reason, e.ReasonNote = true, rec.Reason, rec.Note
	}
	return e
}

func (s *Server) baseEntry(m ai.Model, selected, activeEmbed string) modelEntry {
	used := m.ID == selected && !m.IsEmbedding()
	if m.IsEmbedding() {
		used = m.ID == activeEmbed
	}
	return modelEntry{
		ID: m.ID, Name: m.Name, Role: m.Role, Repo: m.Repo, File: m.File, SizeBytes: m.SizeBytes,
		MinRAMGB: m.MinRAMGB, License: m.License,
		Installed:       ai.Installed(s.dataDir, m.ID),
		FitsThisMachine: ai.FitsThisMachine(m),
		Selected:        used,
		Downloading:     s.downloads.Downloading(m.ID),
	}
}

func (s *Server) modelList(w http.ResponseWriter, r *http.Request) error {
	selected, err := s.selectedModel(r)
	if err != nil {
		return err
	}
	activeEmbed := s.activeEmbeddingModel(r)
	out := []modelEntry{}
	for _, m := range ai.Catalog() {
		out = append(out, s.entry(m, selected, activeEmbed))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func pathModel(r *http.Request) (ai.Model, error) {
	m, ok := ai.FindModel(r.PathValue("id"))
	if !ok {
		return m, notFound("Model not found")
	}
	return m, nil
}

func (s *Server) modelGet(w http.ResponseWriter, r *http.Request) error {
	m, err := pathModel(r)
	if err != nil {
		return err
	}
	selected, err := s.selectedModel(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.entry(m, selected, s.activeEmbeddingModel(r)))
	return nil
}

// modelDownload handles POST /v1/models/{id}/download. One download runs at a time.
func (s *Server) modelDownload(w http.ResponseWriter, r *http.Request) error {
	m, err := pathModel(r)
	if err != nil {
		return err
	}
	id, err := s.downloads.Start(m)
	switch {
	case errors.Is(err, ai.ErrInstalled):
		return conflict("This model is already downloaded")
	case errors.Is(err, ai.ErrBusy):
		return conflict("Another model is downloading. Wait for it or cancel it first")
	case err != nil:
		return err
	}
	// Item 39: model-download-done fires when the transfer ends; the payload is
	// the model id only. The goroutine ends with the process either way.
	go func(id string) {
		s.downloads.Wait(id)
		if st, ok := s.downloads.Status(id); ok && st.State == ai.DownloadDone {
			s.events.Publish("model-download-done", map[string]any{"model_id": st.ModelID})
		}
	}(id)
	writeJSON(w, http.StatusAccepted, map[string]string{"download_id": id})
	return nil
}

func (s *Server) downloadStatus(w http.ResponseWriter, r *http.Request) error {
	st, ok := s.downloads.Status(r.PathValue("download_id"))
	if !ok {
		return notFound("Download not found")
	}
	writeJSON(w, http.StatusOK, st)
	return nil
}

// downloadCancel stops a transfer and keeps the .part file so a later download resumes it.
func (s *Server) downloadCancel(w http.ResponseWriter, r *http.Request) error {
	if !s.downloads.Cancel(r.PathValue("download_id")) {
		return notFound("Download not found")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// modelTokenPut handles PUT /v1/models/token: the optional Hugging Face token for gated models.
// It lives in memory only — a restart drops it, and nothing is written to disk.
func (s *Server) modelTokenPut(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Token *string `json:"token"`
	}
	if r.ContentLength != 0 { // the body is optional; an empty one is a no-op
		if err := decodeJSON(w, r, &body); err != nil {
			return err
		}
	}
	tok := ""
	if body.Token != nil {
		tok = strings.TrimSpace(*body.Token)
		if len(tok) > 4096 {
			return validationError("token", "token is too long")
		}
	}
	s.downloads.SetToken(tok)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// modelTokenDelete handles DELETE /v1/models/token: drops the in-memory token.
func (s *Server) modelTokenDelete(w http.ResponseWriter, r *http.Request) error {
	s.downloads.SetToken("")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// modelDelete removes a downloaded model. The local server is stopped first if it has the model
// loaded, and the selection is cleared if this model was selected.
func (s *Server) modelDelete(w http.ResponseWriter, r *http.Request) error {
	m, err := pathModel(r)
	if err != nil {
		return err
	}
	if s.downloads.Downloading(m.ID) {
		return conflict("This model is downloading. Cancel the download first")
	}
	if !ai.Installed(s.dataDir, m.ID) {
		return notFound("This model is not downloaded")
	}
	// Resolve the active embedding model before the file goes away: only then can a choice be
	// told apart from the automatic fallback.
	activeEmbed := s.activeEmbeddingModel(r)
	if s.local != nil {
		s.local.StopIfLoaded(m.ID)
	}
	if err := os.Remove(m.Path(s.dataDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	selected, err := s.selectedModel(r)
	if err != nil {
		return err
	}
	if selected == m.ID {
		if err := s.putSetting(r.Context(), "ai.selected_model", ""); err != nil {
			return err
		}
	}
	if activeEmbed == m.ID {
		if err := s.putSetting(r.Context(), "search.embedding_model", ""); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
