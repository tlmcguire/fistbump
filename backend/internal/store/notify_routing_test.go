package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNotificationRoutingValidation(t *testing.T) {
	long := `{"kinds":{` + strings.Repeat(`"a":{"mode":"off","sound":false},`, 200) + `"b":{"mode":"off"}}}`
	many := map[string]routingRule{}
	for i := 0; i <= maxRoutingKinds; i++ {
		many["k"+strings.Repeat("x", i%5)+string(rune('a'+i%26))+string(rune('a'+i/26))] = routingRule{Mode: "off"}
	}
	manyJSON, _ := json.Marshal(routingDoc{Kinds: many})

	cases := []struct {
		name, in string
		ok       bool
	}{
		{"empty means defaults", ``, true},
		{"empty object", `{}`, true},
		{"one kind", `{"kinds":{"new-matches":{"mode":"digest","sound":false}}}`, true},
		{"all modes with sound", `{"digest_at":"09:30","kinds":{"interview":{"mode":"immediate","sound":true},"a":{"mode":"off"},"b":{"mode":"digest"}}}`, true},
		{"midnight and last minute", `{"digest_at":"23:59"}`, true},
		{"not json", `nope`, false},
		{"array", `[]`, false},
		{"unknown field", `{"kinds":{},"extra":1}`, false},
		{"trailing document", `{} {}`, false},
		{"bad mode", `{"kinds":{"interview":{"mode":"later"}}}`, false},
		{"missing mode", `{"kinds":{"interview":{"sound":true}}}`, false},
		{"bad kind name", `{"kinds":{"Not A Slug":{"mode":"off"}}}`, false},
		{"empty kind name", `{"kinds":{"":{"mode":"off"}}}`, false},
		{"digest hour 24", `{"digest_at":"24:00"}`, false},
		{"digest no zero pad", `{"digest_at":"9:00"}`, false},
		{"digest minute 60", `{"digest_at":"09:60"}`, false},
		{"sound not bool", `{"kinds":{"a":{"mode":"off","sound":"yes"}}}`, false},
		{"too big", long, false},
		{"too many kinds", string(manyJSON), false},
	}
	for _, c := range cases {
		err := validateNotificationRouting(c.in)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestNotificationRoutingSetting(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	got, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got["notifications.routing"] != "" {
		t.Fatalf("default must be empty (today's behaviour), got %v", got["notifications.routing"])
	}
	doc := `{"digest_at":"08:00","kinds":{"new-matches":{"mode":"digest","sound":false}}}`
	enc, _ := json.Marshal(doc)
	if err := s.PutSettings(ctx, map[string]json.RawMessage{"notifications.routing": enc}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings(ctx)
	if got["notifications.routing"] != doc {
		t.Errorf("round trip: %v", got["notifications.routing"])
	}
	bad, _ := json.Marshal(`{"kinds":{"a":{"mode":"never"}}}`)
	err = s.PutSettings(ctx, map[string]json.RawMessage{"notifications.routing": bad})
	if err == nil {
		t.Fatal("a bad mode must be rejected")
	}
	if se, ok := err.(*SettingError); !ok || se.Key != "notifications.routing" {
		t.Errorf("want a SettingError on the key, got %v", err)
	}
	got, _ = s.GetSettings(ctx)
	if got["notifications.routing"] != doc {
		t.Errorf("a rejected write must leave the stored value: %v", got["notifications.routing"])
	}
	empty, _ := json.Marshal("")
	if err := s.PutSettings(ctx, map[string]json.RawMessage{"notifications.routing": empty}); err != nil {
		t.Fatal(err)
	}
}
