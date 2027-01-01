package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/plugins"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestPluginCatalogLifecycle(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	official := plugins.Official().Plugins[0]
	update := official
	update.Version = "1.2.0"
	update.Commands = []plugins.Command{{ID: "home", Label: "Open Home from plugin", View: "home"}}
	remote := plugins.Catalog{SchemaVersion: 1, Plugins: []plugins.Manifest{update}}
	s.pluginCatalogHTTP = &http.Client{Transport: discoveryFeedTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == plugins.StatsURL {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"schema_version":1,"plugins":{"quick-navigation":{"stars":7}}}`)), Header: http.Header{}}, nil
		}
		if req.URL.String() != plugins.CatalogURL {
			t.Fatalf("unexpected plugin catalog URL: %s", req.URL)
		}
		raw, _ := json.Marshal(remote)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Header: http.Header{}}, nil
	})}

	start := apiJSON(t, s, http.MethodPost, "/v1/plugins", map[string]string{"id": official.ID, "version": official.Version})
	var item store.InstalledPlugin
	if start.Code != 200 || json.Unmarshal(start.Body.Bytes(), &item) != nil || !item.Enabled {
		t.Fatalf("could not install bundled plugin: %d %s", start.Code, start.Body)
	}
	if rec := apiJSON(t, s, http.MethodPut, "/v1/plugins/"+official.ID, map[string]bool{"enabled": false}); rec.Code != 200 {
		t.Fatalf("could not disable plugin: %d %s", rec.Code, rec.Body)
	}
	rec := apiJSON(t, s, http.MethodGet, "/v1/plugins/catalog?refresh=1", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":"1.2.0"`) || !strings.Contains(rec.Body.String(), `"stars":7`) {
		t.Fatalf("expected reviewed update: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodPost, "/v1/plugins", map[string]string{"id": official.ID, "version": update.Version})
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Enabled || item.Manifest.Version != update.Version {
		t.Fatalf("update lost disabled state: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodPost, "/v1/plugins", map[string]string{"id": official.ID, "version": official.Version}); rec.Code != 409 {
		t.Fatalf("downgrade accepted: %d %s", rec.Code, rec.Body)
	}
	if rec := apiJSON(t, s, http.MethodDelete, "/v1/plugins/"+official.ID, nil); rec.Code != 204 {
		t.Fatalf("plugin removal failed: %d %s", rec.Code, rec.Body)
	}
	rec = apiJSON(t, s, http.MethodGet, "/v1/plugins", nil)
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("deleted plugin still listed: %s", rec.Body)
	}
}

func TestPluginManifestRejectsExecutableActions(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	body := `{"manifest":{"id":"test-plugin","name":"Test","description":"Test plugin","publisher":"Local","version":"1.0.0","commands":[{"id":"go","label":"Run","view":"home","script":"alert(1)"}]}}`
	bad := json.RawMessage(body)
	response := apiJSON(t, s, http.MethodPost, "/v1/plugins", bad)
	if response.Code != 422 || !strings.Contains(response.Body.String(), "script") {
		t.Fatalf("unsupported executable field accepted: %d %s", response.Code, response.Body)
	}
}

func TestPluginManifestWidgetValidation(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	widgetOnly := `{"manifest":{"id":"widget-only","name":"Widget only","description":"A Home widget","publisher":"Local","version":"1.0.0","widgets":[{"id":"note","label":"Note","type":"note","text":"Hello"}]}}`
	rec := apiJSON(t, s, http.MethodPost, "/v1/plugins", json.RawMessage(widgetOnly))
	var item store.InstalledPlugin
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || len(item.Manifest.Widgets) != 1 {
		t.Fatalf("widget-only manifest was not installed: %d %s", rec.Code, rec.Body)
	}
	bad := `{"manifest":{"id":"bad-widget","name":"Bad widget","description":"No code","publisher":"Local","version":"1.0.0","widgets":[{"id":"note","label":"Note","type":"note","text":"Hello","build":"alert(1)"}]}}`
	rec = apiJSON(t, s, http.MethodPost, "/v1/plugins", json.RawMessage(bad))
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "build") {
		t.Fatalf("executable widget field accepted: %d %s", rec.Code, rec.Body)
	}
}

func TestPluginCompatibilityAndPreviews(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	s.version = "0.8.0"
	rec := apiJSON(t, s, http.MethodGet, "/v1/plugins/catalog", nil)
	var catalog struct {
		AppVersion string            `json:"app_version"`
		Previews   map[string]string `json:"previews"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &catalog) != nil || catalog.AppVersion != "0.8.0" ||
		!strings.HasPrefix(catalog.Previews["quick-navigation"], "data:image/jpeg;base64,") {
		t.Fatalf("catalog metadata missing: %d %s", rec.Code, rec.Body)
	}
	body := `{"manifest":{"id":"future","name":"Future","description":"Needs a newer app","publisher":"Local","version":"1.0.0","min_app_version":"9.0.0","commands":[{"id":"go","label":"Go","view":"home"}]}}`
	if rec := apiJSON(t, s, http.MethodPost, "/v1/plugins", json.RawMessage(body)); rec.Code != 409 {
		t.Fatalf("incompatible plugin installed: %d %s", rec.Code, rec.Body)
	}
	bad := `{"manifest":{"id":"link","name":"Link","description":"d","publisher":"Local","version":"1.0.0","homepage":"https://example.com/x","commands":[{"id":"go","label":"Go","view":"home"}]}}`
	if rec := apiJSON(t, s, http.MethodPost, "/v1/plugins", json.RawMessage(bad)); rec.Code != 422 {
		t.Fatalf("non-GitHub plugin page accepted: %d %s", rec.Code, rec.Body)
	}
}

// The example plugins install from their JSON the way Settings → Import plugin JSON sends them, then toggle and remove.
func TestExamplePluginsImportAndRemove(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	for _, dir := range []string{"daily-review", "contract-presets"} {
		raw, err := os.ReadFile("../../../plugins-example/" + dir + "/plugin.json")
		if err != nil {
			t.Fatal(err)
		}
		rec := apiJSON(t, s, http.MethodPost, "/v1/plugins", map[string]json.RawMessage{"manifest": raw})
		var item store.InstalledPlugin
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &item) != nil || !item.Enabled || item.Manifest.ID != dir {
			t.Fatalf("%s did not install: %d %s", dir, rec.Code, rec.Body)
		}
		if rec := apiJSON(t, s, http.MethodPut, "/v1/plugins/"+dir, map[string]bool{"enabled": false}); rec.Code != 200 {
			t.Fatalf("%s did not disable: %d %s", dir, rec.Code, rec.Body)
		}
		if rec := apiJSON(t, s, http.MethodDelete, "/v1/plugins/"+dir, nil); rec.Code != 204 {
			t.Fatalf("%s did not remove: %d %s", dir, rec.Code, rec.Body)
		}
	}
	if rec := apiJSON(t, s, http.MethodGet, "/v1/plugins", nil); strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("removed examples still listed: %s", rec.Body)
	}
}
