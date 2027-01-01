package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/ai"
	"github.com/tlmcguire/fistbump/backend/internal/parser"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func (s *Server) settingsGet(w http.ResponseWriter, r *http.Request) error {
	s.endVacation(r.Context())
	values, err := s.store.GetSettings(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, publicSettings(values))
	return nil
}

// publicSettings drops the rows that hold a digest: the lock keeps its password and recovery-code
// hashes in the settings table, and neither the renderer, nor a backup file, nor anything else on
// the way out ever needs them. The app itself reads them straight from the store.
func publicSettings(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		if secretSetting(k) {
			continue
		}
		out[k] = v
	}
	return out
}

// settingsPut validates every value, writes them in one transaction and returns the full map.
// The selected writing model and the chosen embedding model must be in the catalog and
// downloaded, and a remote base URL must pass the same check as PUT /v1/ai/remote.
func (s *Server) settingsPut(w http.ResponseWriter, r *http.Request) error {
	var body map[string]json.RawMessage
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := store.ValidateSettings(body); err != nil {
		return settingError(err)
	}
	var selected, baseURL *string
	if raw, ok := body["ai.selected_model"]; ok {
		var id string
		json.Unmarshal(raw, &id) // validated above
		if id != "" {
			m, known := ai.FindModel(id)
			if !known {
				return validationError("ai.selected_model", "ai.selected_model is not a model in the catalog")
			}
			if m.IsEmbedding() {
				return validationError("ai.selected_model", "Embedding models write nothing; pick a writing model")
			}
			if !ai.Installed(s.dataDir, id) {
				return validationError("ai.selected_model", "Download this model before selecting it")
			}
		}
		selected = &id
	}
	if raw, ok := body["search.embedding_model"]; ok {
		var id string
		json.Unmarshal(raw, &id) // validated above
		if id != "" {
			m, known := ai.FindModel(id)
			if !known || !m.IsEmbedding() {
				return validationError("search.embedding_model", "search.embedding_model is not an embedding model in the catalog")
			}
			if !ai.Installed(s.dataDir, id) {
				return validationError("search.embedding_model", "Download this model before selecting it")
			}
		}
	}
	if raw, ok := body["ai.remote.base_url"]; ok {
		var u string
		json.Unmarshal(raw, &u)
		if u != "" {
			clean, err := ai.ValidateBaseURL(u)
			if err != nil {
				return validationError("ai.remote.base_url", err.Error())
			}
			body["ai.remote.base_url"] = mustJSON(clean)
			u = clean
		}
		baseURL = &u
	}
	if raw, ok := body["ai.remote.provider"]; ok {
		var p string
		json.Unmarshal(raw, &p)
		prov, err := ai.ValidateProvider(p)
		if err != nil {
			return validationError("ai.remote.provider", err.Error())
		}
		body["ai.remote.provider"] = mustJSON(prov)
	}

	before, err := s.store.GetSettings(r.Context())
	if err != nil {
		return err
	}
	// Item 39: webhook URLs stay loopback-only unless the acknowledgement is on;
	// the event list is limited to the whitelist.
	if raw, ok := body["automation.webhook_url"]; ok {
		var u string
		json.Unmarshal(raw, &u)
		if u != "" {
			clean, err := validateWebhookURL(u)
			if err != nil {
				return validationError("automation.webhook_url", err.Error())
			}
			parsed, _ := url.Parse(clean)
			if !webhookLoopback(parsed) {
				allowRemote := before["automation.webhook_allow_remote"] == "on"
				if rawAck, okAck := body["automation.webhook_allow_remote"]; okAck {
					var ack string
					json.Unmarshal(rawAck, &ack)
					allowRemote = ack == "on"
				}
				if !allowRemote {
					return validationError("automation.webhook_url", "remote webhook addresses need the acknowledgement (automation.webhook_allow_remote)")
				}
			}
			body["automation.webhook_url"] = mustJSON(clean)
		}
	}
	if raw, ok := body["automation.webhook_events"]; ok {
		var list []string
		json.Unmarshal(raw, &list)
		for _, e := range list {
			if !isWhitelistedEvent(e) {
				return validationError("automation.webhook_events", "unknown hook event "+e)
			}
		}
	}
	if err := s.store.PutSettings(r.Context(), body); err != nil {
		return settingError(err)
	}

	// Item 47: keep the skill dictionary in step with the person's aliases, so gap analysis and
	// skill-first search use the new set from the very next search.
	if raw, ok := body["search.skill_aliases"]; ok {
		var aliases map[string]string
		if err := json.Unmarshal(raw, &aliases); err == nil {
			parser.ApplyUserAliases(aliases)
		}
	}

	// A new model selection stops the server, so the next request loads the new model.
	if selected != nil && *selected != before["ai.selected_model"] && s.local != nil {
		s.local.Stop()
	}
	// Keep the remote client in step with its settings. Configure drops the key if the host changed.
	_, providerChanged := body["ai.remote.provider"]
	if _, ok := body["ai.remote.model"]; ok || baseURL != nil || providerChanged {
		after, err := s.store.GetSettings(r.Context())
		if err != nil {
			return err
		}
		u, _ := after["ai.remote.base_url"].(string)
		m, _ := after["ai.remote.model"].(string)
		p, _ := after["ai.remote.provider"].(string)
		if u == "" {
			s.remote.Clear()
		} else if err := s.remote.Configure(u, m, "", p); err != nil {
			return validationError("ai.remote.base_url", err.Error())
		}
	}
	var paused string
	_ = json.Unmarshal(body["search.schedules_paused"], &paused)
	if paused == "on" {
		// a new pause starts without the last trip's summary
		if _, ok := body["search.schedules_away_summary"]; !ok {
			_ = s.store.PutSettings(r.Context(), map[string]json.RawMessage{"search.schedules_away_summary": json.RawMessage(`""`)})
		}
	}
	if paused == "off" && before["search.schedules_paused"] == "on" {
		// resumed by hand: say what was missed, drop the resume date, then let the scheduler catch up
		_, _ = s.store.RecordAwaySummary(r.Context(), time.Now())
		_ = s.store.PutSettings(r.Context(), map[string]json.RawMessage{"search.schedules_resume_on": json.RawMessage(`""`)})
		select {
		case s.scheduleWake <- struct{}{}:
		default:
		}
	}
	return s.settingsGet(w, r)
}

func settingError(err error) error {
	var bad *store.SettingError
	if errors.As(err, &bad) {
		return validationError(bad.Key, bad.Message)
	}
	return err
}
