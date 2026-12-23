package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func raw(m map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range m {
		out[k] = json.RawMessage(v)
	}
	return out
}

func TestSettingsDefaultsAndWrite(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	got, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(knownSettings) {
		t.Errorf("got %d keys, want %d", len(got), len(knownSettings))
	}
	if got["ai.mode"] != "auto" || got["ai.idle_minutes"] != 5 || got["ai.remote.model"] != "" {
		t.Errorf("defaults wrong: %v", got)
	}
	if err := s.PutSettings(ctx, raw(map[string]string{"ai.idle_minutes": "9", "connectors.greenhouse.boards": `["acme"]`, "ai.mode": `"rules"`})); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings(ctx)
	if got["ai.idle_minutes"] != 9 || got["ai.mode"] != "rules" || got["connectors.greenhouse.boards"].([]string)[0] != "acme" {
		t.Errorf("after put: %v", got)
	}
}

func TestSettingsBadValueWritesNothing(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	err := s.PutSettings(ctx, raw(map[string]string{"ai.idle_minutes": "9", "jobs.trash_days": "0"}))
	var bad *SettingError
	if !errors.As(err, &bad) || bad.Key != "jobs.trash_days" {
		t.Fatalf("err = %v, want SettingError on jobs.trash_days", err)
	}
	if got, _ := s.GetSettings(ctx); got["ai.idle_minutes"] != 5 {
		t.Errorf("a valid key was written despite a bad one: %v", got["ai.idle_minutes"])
	}
}

func TestSettingsRejects(t *testing.T) {
	for name, in := range map[string]map[string]string{
		"unknown key":     {"nope": `1`},
		"secret key":      {"ai.remote.api_key": `"sk-123"`},
		"token key":       {"models.token": `"x"`},
		"wrong int type":  {"ai.idle_minutes": `"five"`},
		"fractional int":  {"ai.idle_minutes": `1.5`},
		"bad enum":        {"ai.mode": `"magic"`},
		"string not list": {"connectors.greenhouse.boards": `"acme"`},
		"null list":       {"connectors.greenhouse.boards": `null`},
		"below minimum":   {"jobs.retention_days": `0`},
		"cadence zero":    {"followup.applied_days": `0`},
		"nudge bad enum":  {"followup.nudge_notifications": `"maybe"`},
	} {
		if err := ValidateSettings(raw(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Item 47: the skill aliases setting is an object of alias -> skill, validated and round-tripped.
func TestSkillAliasesSetting(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	got, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := got["search.skill_aliases"].(map[string]string); !ok || len(m) != 0 {
		t.Errorf("default skill aliases = %#v, want an empty map", got["search.skill_aliases"])
	}

	if err := s.PutSettings(ctx, raw(map[string]string{
		"search.skill_aliases": `{"our cms":"contentful","build pipeline":"kubernetes"}`,
	})); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings(ctx)
	m, ok := got["search.skill_aliases"].(map[string]string)
	if !ok || m["our cms"] != "contentful" || m["build pipeline"] != "kubernetes" {
		t.Errorf("after put: %#v", got["search.skill_aliases"])
	}

	var tooMany strings.Builder
	tooMany.WriteString("{")
	for i := 0; i < 201; i++ {
		if i > 0 {
			tooMany.WriteString(",")
		}
		fmt.Fprintf(&tooMany, `"a%d":"b"`, i)
	}
	tooMany.WriteString("}")

	for name, in := range map[string]string{
		"not an object": `["our cms"]`,
		"empty alias":   `{"":"contentful"}`,
		"empty skill":   `{"our cms":""}`,
		"too many":      tooMany.String(),
	} {
		if err := ValidateSettings(raw(map[string]string{"search.skill_aliases": in})); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
