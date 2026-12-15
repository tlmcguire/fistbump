package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

// The personal-intelligence routes. What is learned about the person is sealed in the database (see the
// secure package); these handlers only ever return it to the app itself, on the local socket.

func intelError(err error, what string) error {
	if errors.Is(err, store.ErrLocked) {
		return &apiError{Status: http.StatusConflict, Code: "intelligence_locked",
			Message: "The intel data was saved with a different key. Reset it to start again."}
	}
	return storeError(err, what)
}

func (s *Server) intelLearning(r *http.Request) bool {
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return true
	}
	return values["intelligence.learning"] != "off"
}

// tailorIntel is what the on-device model may be told about the person. Nothing when learning is off,
// when the person turned this use off, or when the data cannot be read; only the local engine ever
// sees it (Remote.Suggest clears it before it builds a prompt).
func (s *Server) tailorIntel(ctx context.Context) *ai.Intel {
	values, err := s.store.GetSettings(ctx)
	if err != nil || values["intelligence.learning"] == "off" || values["intelligence.tailor"] == "off" {
		return nil
	}
	tc, err := s.intel.TailorContext(ctx)
	if err != nil {
		return nil
	}
	in := &ai.Intel{Likes: tc.Likes, Avoids: tc.Avoids, Learning: tc.Learning, Notes: tc.Notes}
	if in.Empty() {
		return nil
	}
	return in
}

type intelOverviewResponse struct {
	store.Overview
	KeySource string `json:"key_source"`
	Tailor    bool   `json:"tailor"` // the on-device model may read a short profile when it tailors
}

func (s *Server) intelligenceGet(w http.ResponseWriter, r *http.Request) error {
	ov, err := s.intel.Overview(r.Context(), s.intelLearning(r))
	if err != nil {
		return intelError(err, "Intelligence")
	}
	values, _ := s.store.GetSettings(r.Context())
	writeJSON(w, http.StatusOK, intelOverviewResponse{Overview: ov, KeySource: s.dataKeySource, Tailor: values["intelligence.tailor"] != "off"})
	return nil
}

func (s *Server) intelligenceBrief(w http.ResponseWriter, r *http.Request) error {
	brief, err := s.intel.Brief(r.Context())
	if err != nil {
		return intelError(err, "Intelligence")
	}
	writeJSON(w, http.StatusOK, map[string]string{"brief": brief})
	return nil
}

func (s *Server) intelligenceLearningPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	value := "off"
	if b.Enabled {
		value = "on"
	}
	raw, _ := json.Marshal(value)
	if err := s.store.PutSettings(r.Context(), map[string]json.RawMessage{"intelligence.learning": raw}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": b.Enabled})
	return nil
}

func (s *Server) intelligenceForget(w http.ResponseWriter, r *http.Request) error {
	if err := s.intel.Forget(r.Context()); err != nil {
		return intelError(err, "Intelligence")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

const maxIntelText = 200

func cleanIntelText(field, v string, required bool) (string, error) {
	v = strings.TrimSpace(v)
	if required && v == "" {
		return "", validationError(field, "Enter a "+field)
	}
	if len(v) > maxIntelText*2 {
		return "", validationError(field, "The "+field+" is too long")
	}
	return v, nil
}

func (s *Server) intelligenceSkillPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Note   string `json:"note"`
		Since  string `json:"since"`
		AtWork bool   `json:"at_work"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	name, err := cleanIntelText("name", b.Name, true)
	if err != nil {
		return err
	}
	if len(name) > 80 {
		return validationError("name", "The name is too long")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if b.Status == "" {
		b.Status = "learning"
	}
	if !store.SkillStatuses[b.Status] {
		return validationError("status", "status must be learning, want or practiced")
	}
	sk, err := s.intel.PutSkillDated(r.Context(), name, b.Status, note, b.Since, b.AtWork)
	if err != nil {
		return intelError(err, "Skill")
	}
	writeJSON(w, http.StatusOK, sk)
	return nil
}

func (s *Server) intelligenceSkillDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeleteSkill(r.Context(), id); err != nil {
		return intelError(err, "Skill")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) intelligencePreferencePut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Kind     string `json:"kind"`
		Value    string `json:"value"`
		Polarity int    `json:"polarity"`
		Note     string `json:"note"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if !store.PreferenceKinds[b.Kind] {
		return validationError("kind", "kind must be skill, company, mode, place or word")
	}
	value, err := cleanIntelText("value", b.Value, true)
	if err != nil {
		return err
	}
	if len(value) > 80 {
		return validationError("value", "The value is too long")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if b.Polarity != 1 && b.Polarity != -1 {
		return validationError("polarity", "polarity must be 1 (like) or -1 (dislike)")
	}
	p, err := s.intel.PutPreference(r.Context(), b.Kind, value, b.Polarity, note)
	if err != nil {
		return intelError(err, "Preference")
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (s *Server) intelligencePreferenceDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeletePreference(r.Context(), id); err != nil {
		return intelError(err, "Preference")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) intelligenceFeedback(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		JobID    int64  `json:"job_id"`
		Polarity int    `json:"polarity"`
		Note     string `json:"note"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if b.JobID < 1 {
		return validationError("job_id", "Choose a job")
	}
	if b.Polarity != 1 && b.Polarity != -1 {
		return validationError("polarity", "polarity must be 1 (like) or -1 (dislike)")
	}
	note, err := cleanIntelText("note", b.Note, false)
	if err != nil {
		return err
	}
	if err := s.intel.Feedback(r.Context(), b.JobID, b.Polarity, note); err != nil {
		return intelError(err, "Job")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- muted traits ----------

func (s *Server) intelligenceMutePut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Kind  string `json:"kind"`
		Label string `json:"label"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if !store.PreferenceKinds[b.Kind] {
		return validationError("kind", "kind must be skill, company, mode, place or word")
	}
	label, err := cleanIntelText("label", b.Label, true)
	if err != nil {
		return err
	}
	m, err := s.intel.PutMute(r.Context(), b.Kind, label)
	if err != nil {
		return intelError(err, "Mute")
	}
	writeJSON(w, http.StatusOK, m)
	return nil
}

func (s *Server) intelligenceMuteDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeleteMute(r.Context(), id); err != nil {
		return intelError(err, "Mute")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- the win log ----------

func (s *Server) intelligenceWinPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		ID         int64    `json:"id"`
		OccurredOn string   `json:"occurred_on"`
		Title      string   `json:"title"`
		Impact     string   `json:"impact"`
		Tags       []string `json:"tags"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	title, err := cleanIntelText("title", b.Title, true)
	if err != nil {
		return err
	}
	impact, err := cleanIntelText("impact", b.Impact, false)
	if err != nil {
		return err
	}
	if len(b.Tags) > 8 {
		b.Tags = b.Tags[:8]
	}
	win, err := s.intel.PutWin(r.Context(), b.ID, b.OccurredOn, title, impact, b.Tags)
	if err != nil {
		return intelError(err, "Win")
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}

func (s *Server) intelligenceWinDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DeleteWin(r.Context(), id); err != nil {
		return intelError(err, "Win")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// intelligenceWinUse adds the win's bullet to the current role on the resume; the person chose it by
// pressing the button, which is the review step.
func (s *Server) intelligenceWinUse(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	win, err := s.intel.UseWin(r.Context(), id)
	if errors.Is(err, store.ErrConflict) {
		return conflict("The resume has no current role to add this to. Add a role with no end date first.")
	}
	if err != nil {
		return intelError(err, "Win")
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}

func (s *Server) intelligenceWinDismiss(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.intel.DismissWin(r.Context(), id); err != nil {
		return intelError(err, "Win")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- career ----------

func (s *Server) intelligenceCareerPut(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		store.Career
		PauseSearches bool `json:"pause_searches"` // also pause the scheduled searches (the landing choice)
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if len(b.Company) > 120 || len(b.Title) > 120 {
		return validationError("title", "That is too long")
	}
	if b.Pay < 0 || b.Pay > 100_000_000 {
		return validationError("pay", "Enter a yearly pay between 0 and 100,000,000")
	}
	c, err := s.intel.PutCareer(r.Context(), b.Career)
	if err != nil {
		return intelError(err, "Career")
	}
	if b.PauseSearches {
		raw, _ := json.Marshal("on")
		if err := s.store.PutSettings(r.Context(), map[string]json.RawMessage{"search.schedules_paused": raw}); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, c)
	return nil
}

func (s *Server) intelligencePacket(w http.ResponseWriter, r *http.Request) error {
	md, err := s.intel.Packet(r.Context(), r.URL.Query().Get("since"))
	if err != nil {
		return intelError(err, "Packet")
	}
	writeJSON(w, http.StatusOK, map[string]string{"markdown": md})
	return nil
}

// ---------- why a job matches, and what to say about it ----------

func (s *Server) intelligenceExplain(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	text, score, reasons, err := s.intel.Explain(r.Context(), id)
	if err != nil {
		return intelError(err, "Job")
	}
	engine := "rules"
	//Only a model that is already running is asked, and only the labels above leave Intel: no posting
	//or resume text. Any failure keeps the plain sentence.
	if l, ok := s.rounds.engines.Local.(*ai.Local); ok && l.Running() && len(reasons) > 0 {
		cctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		reply, cerr := l.Chat(cctx, []ai.Message{
			{Role: "system", Content: "You explain job matches in one plain sentence of at most 25 words. Use only the facts given. Do not invent anything."},
			{Role: "user", Content: "Match score " + strconv.Itoa(score) + " out of 100. Traits that moved it (+ pulls toward, - pulls away): " + strings.Join(reasons, "; ") + "."},
		}, 80, false)
		cancel()
		if cerr == nil {
			if line := strings.TrimSpace(strings.Split(strings.TrimSpace(reply), "\n")[0]); line != "" && len(line) < 240 {
				text, engine = line, "local"
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text, "score": score, "engine": engine})
	return nil
}

func (s *Server) intelligenceStories(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	stories, err := s.intel.Stories(r.Context(), id)
	if err != nil {
		return intelError(err, "Job")
	}
	writeJSON(w, http.StatusOK, map[string]any{"stories": stories})
	return nil
}

// ---------- backup ----------

func (s *Server) intelligenceExport(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Passphrase string `json:"passphrase"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	if len([]rune(b.Passphrase)) < store.MinPassphrase {
		return validationError("passphrase", "Use a passphrase of at least 8 characters")
	}
	data, err := s.intel.Export(r.Context(), b.Passphrase)
	if err != nil {
		return intelError(err, "Intel data")
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": base64.StdEncoding.EncodeToString(data)})
	return nil
}

func (s *Server) intelligenceImport(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Passphrase string `json:"passphrase"`
		Data       string `json:"data"`
	}
	if err := decodeJSON(w, r, &b); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b.Data))
	if err != nil {
		return validationError("data", "That file is not an Intel backup")
	}
	if err := s.intel.Import(r.Context(), b.Passphrase, raw); err != nil {
		if errors.Is(err, store.ErrBackup) {
			return validationError("passphrase", "That is not a backup, or the passphrase is wrong")
		}
		return intelError(err, "Intel data")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
