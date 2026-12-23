package plugins

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const examplesDir = "../../../plugins-example"

func exampleManifests(t *testing.T) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(examplesDir, "*", "plugin.json"))
	if err != nil || len(paths) < 3 {
		t.Fatalf("expected the daily-review, contract-presets and template examples, found %v (%v)", paths, err)
	}
	out := map[string][]byte{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(filepath.Dir(p))] = raw
	}
	return out
}

// Every example is a manifest the app's own importer accepts.
func TestExamplesAreValidManifests(t *testing.T) {
	official := map[string]bool{}
	for _, m := range Official().Plugins {
		official[m.ID] = true
	}
	for dir, raw := range exampleManifests(t) {
		m, err := DecodeManifest(raw)
		if err != nil {
			t.Errorf("%s: %v", dir, err)
			continue
		}
		if official[m.ID] {
			t.Errorf("%s: id %q is already a bundled plugin", dir, m.ID)
		}
		if dir != "template" && m.ID != dir {
			t.Errorf("%s: folder name and plugin id %q should match", dir, m.ID)
		}
		if !Compatible(m, "0.8.0") {
			t.Errorf("%s: does not support the release it names as its minimum", dir)
		}
	}
}

// A plugin is data: the only address an example may carry is its GitHub page, so none can make a request.
func TestExamplesMakeNoNetworkCalls(t *testing.T) {
	url := regexp.MustCompile(`https?://[^\s"]+`)
	for dir, raw := range exampleManifests(t) {
		m, err := DecodeManifest(raw)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		for _, u := range url.FindAllString(string(raw), -1) {
			if u != m.Homepage {
				t.Errorf("%s: %q is not the plugin's GitHub page", dir, u)
			}
		}
		for _, c := range m.Commands {
			if c.View == "" && c.Preset == nil {
				t.Errorf("%s/%s: a command must be a view or a preset", dir, c.ID)
			}
		}
		if strings.Contains(string(raw), "javascript:") || strings.Contains(string(raw), "<script") {
			t.Errorf("%s: contains script text", dir)
		}
	}
}
