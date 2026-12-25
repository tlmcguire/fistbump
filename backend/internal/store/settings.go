package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/models"
)

type settingKind int

const (
	kindString settingKind = iota
	kindInt
	kindStrings
	kindMap
)

// settingDef describes one known key. Allowed limits a string to a set; Min bounds an integer.
type settingDef struct {
	kind    settingKind
	def     any
	min     int
	max     int // 0 means no upper bound
	allowed []string
	// check, when set, vets a string value beyond the allowed set (a JSON document, say).
	check func(string) error
}

// knownSettings is every row of the settings table in docs/api.md.
var knownSettings = map[string]settingDef{
	"search.schedules_paused": {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	// Item 56: the day paused schedules start again (YYYY-MM-DD, local time; empty means until resumed by hand),
	// and the "while you were away" summary written when they do. The summary is JSON the app writes and clears.
	"search.schedules_resume_on":    {kind: kindString, def: ""},
	"search.schedules_away_summary": {kind: kindString, def: ""},
	"automation.run_on_launch":      {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	// Item 39: webhook / script hooks. Remote URLs need the explicit acknowledgement.
	"automation.webhook_url":          {kind: kindString, def: ""},
	"automation.webhook_events":       {kind: kindStrings, def: []string{}},
	"automation.webhook_allow_remote": {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"automation.webhook_last_error":   {kind: kindString, def: ""},
	"automation.auto_tailor":          {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"automation.auto_tailor_min_fit":  {kind: kindInt, def: 70, min: 0},
	"automation.auto_tailor_engine":   {kind: kindString, def: "auto", allowed: []string{"auto", "local", "remote", "rules"}},
	// Item 51: follow-up cadence. Days after applying before an Applied job with no next step is nudged
	// (7 reproduces the original behaviour), and whether those nudges also notify.
	"followup.applied_days":        {kind: kindInt, def: 7, min: 1},
	"followup.screening_days":      {kind: kindInt, def: 0, min: 0},
	"followup.interviewing_days":   {kind: kindInt, def: 0, min: 0},
	"followup.nudge_notifications": {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"intelligence.learning":        {kind: kindString, def: "on", allowed: []string{"off", "on"}},
	"intelligence.tailor":          {kind: kindString, def: "on", allowed: []string{"off", "on"}},
	"search.semantic_boost":        {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"search.embedding_model":       {kind: kindString, def: ""},
	"discovery.alert_inbox":        {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"ai.mode":                      {kind: kindString, def: "auto", allowed: []string{"auto", "local", "remote", "rules"}},
	"ai.selected_model":            {kind: kindString, def: ""},
	// Item 117: per-task model routing; empty falls back to ai.selected_model.
	"ai.model.triage":    {kind: kindString, def: ""},
	"ai.model.tailor":    {kind: kindString, def: ""},
	"ai.model.draft":     {kind: kindString, def: ""},
	"ai.idle_minutes":    {kind: kindInt, def: 5, min: 1},
	"ai.remote.base_url": {kind: kindString, def: ""},
	"ai.remote.model":    {kind: kindString, def: ""},
	// Item 47: the person's own skill aliases, alias -> skill. Fed to parser.ApplyUserAliases.
	"search.skill_aliases": {kind: kindMap, def: map[string]string{}},
	// "" means unset; the client treats it as openai. DELETE /v1/ai/remote writes "".
	"ai.remote.provider":               {kind: kindString, def: "", allowed: []string{"", "openai", "anthropic", "gemini"}},
	"jobs.retention_days":              {kind: kindInt, def: 30, min: 1},
	"jobs.trash_days":                  {kind: kindInt, def: 7, min: 1},
	"connectors.greenhouse.boards":     {kind: kindStrings, def: []string{}},
	"connectors.greenhouse.categories": {kind: kindStrings, def: []string{}},
	"connectors.custom_boards":         {kind: kindStrings, def: []string{}},
	"connectors.community_boards":      {kind: kindStrings, def: []string{}},
	// App lock: minutes of inactivity before the app locks itself; 0 never. The password hash is not a setting.
	"lock.auto_minutes":       {kind: kindInt, def: 0, min: 0},
	"resume.education_layout": {kind: kindString, def: "consolidate", allowed: []string{"consolidate", "split"}},
	"resume.section_order":    {kind: kindStrings, def: models.DefaultResumeSectionOrder()},
	"resume.custom_sections":  {kind: kindString, def: "[]"},
	// Item 76: weekly application goal. 0 is off, and off is the default.
	"goal.weekly_applications": {kind: kindInt, def: 0, min: 0, max: 100},
	// Item 81: per-event delivery rules. "" means the built-in defaults (every kind immediate, no sound).
	"notifications.routing": {kind: kindString, def: "", check: validateNotificationRouting},
	// Item 92: the ids of achievements whose toast has already shown, plus "_init" once the first check has
	// quietly marked what was already earned. Only a marker; what is earned is always computed.
	"achievements.seen": {kind: kindStrings, def: []string{}},
	// Item 97: the weekly review. Off until the person opts in; the language is the one the generated files use.
	"digest.enabled":  {kind: kindString, def: "off", allowed: []string{"off", "on"}},
	"digest.language": {kind: kindString, def: "en", allowed: []string{"en", "es", "fr", "de"}},
	// Item 52: the career track the Resume, Tailor and Library views show.
	"resume.active_track": {kind: kindInt, def: 1, min: 1},
}

// SettingError names the key that failed validation.
type SettingError struct {
	Key, Message string
}

func (e *SettingError) Error() string { return e.Message }

// secretWords mark a key that must never be stored, so secrets never land in SQLite.
var secretWords = []string{"key", "token", "secret", "password"}

// parseSetting checks a JSON value against def and returns the typed value and its stored text.
func parseSetting(key string, def settingDef, raw json.RawMessage) (any, string, error) {
	bad := func(format string, args ...any) error {
		return &SettingError{Key: key, Message: key + " " + fmt.Sprintf(format, args...)}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	switch def.kind {
	case kindString:
		var v string
		if err := dec.Decode(&v); err != nil {
			return nil, "", bad("must be a string")
		}
		if def.allowed != nil {
			ok := false
			for _, a := range def.allowed {
				ok = ok || a == v
			}
			if !ok {
				return nil, "", bad("must be one of %s", strings.Join(def.allowed, ", "))
			}
		}
		if def.check != nil {
			if err := def.check(v); err != nil {
				return nil, "", bad("%s", err.Error())
			}
		}
		if key == "search.schedules_resume_on" && v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return nil, "", bad("must be a date like 2026-12-28, or empty")
			}
		}
		return v, v, nil
	case kindInt:
		var v int
		if err := dec.Decode(&v); err != nil {
			return nil, "", bad("must be a whole number")
		}
		if v < def.min {
			return nil, "", bad("must be at least %d", def.min)
		}
		if def.max > 0 && v > def.max {
			return nil, "", bad("must be at most %d", def.max)
		}
		return v, strconv.Itoa(v), nil
	case kindMap:
		var v map[string]string
		if err := dec.Decode(&v); err != nil {
			return nil, "", bad("must be an object of alias to skill")
		}
		if len(v) > 200 {
			return nil, "", bad("must hold at most 200 aliases")
		}
		clean := map[string]string{}
		for alias, skill := range v {
			alias, skill = strings.TrimSpace(alias), strings.TrimSpace(skill)
			if alias == "" || skill == "" {
				return nil, "", bad("an alias and its skill cannot be empty")
			}
			if len(alias) > 80 || len(skill) > 80 {
				return nil, "", bad("an alias or its skill is too long")
			}
			clean[alias] = skill
		}
		b, _ := json.Marshal(clean)
		return clean, string(b), nil
	default:
		var v []string
		if err := dec.Decode(&v); err != nil || v == nil {
			return nil, "", bad("must be a list of strings")
		}
		b, _ := json.Marshal(v)
		return v, string(b), nil
	}
}

// ValidateSettings checks every key and value without writing. Errors are *SettingError.
func ValidateSettings(values map[string]json.RawMessage) error {
	for key, raw := range values {
		lower := strings.ToLower(key)
		for _, w := range secretWords {
			if strings.Contains(lower, w) {
				return &SettingError{Key: key, Message: key + " looks like a secret and cannot be stored"}
			}
		}
		def, ok := knownSettings[key]
		if !ok {
			return &SettingError{Key: key, Message: key + " is not a known setting"}
		}
		if _, _, err := parseSetting(key, def, raw); err != nil {
			return err
		}
	}
	return nil
}

// GetSettings returns every known key with its typed value, filling defaults for absent rows.
func (s *Store) GetSettings(ctx context.Context) (map[string]any, error) {
	out := make(map[string]any, len(knownSettings))
	for key, def := range knownSettings {
		out[key] = def.def
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, text string
		if err := rows.Scan(&key, &text); err != nil {
			return nil, mapErr(err)
		}
		def, ok := knownSettings[key]
		if !ok {
			continue
		}
		switch def.kind {
		case kindInt:
			if n, err := strconv.Atoi(text); err == nil && n >= def.min {
				out[key] = n
			}
		case kindStrings:
			if list := decodeList(text); list != nil {
				out[key] = list
			}
		case kindMap:
			if m := decodeMap(text); m != nil {
				out[key] = m
			}
		default:
			out[key] = text
		}
	}
	return out, mapErr(rows.Err())
}

// PutSettings validates every value first, then writes them all in one transaction.
func (s *Store) PutSettings(ctx context.Context, values map[string]json.RawMessage) error {
	if err := ValidateSettings(values); err != nil {
		return err
	}
	return s.WithTx(ctx, func(tx *Store) error {
		for key, raw := range values {
			_, text, err := parseSetting(key, knownSettings[key], raw)
			if err != nil {
				return err
			}
			if _, err := tx.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
  ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, text); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}
