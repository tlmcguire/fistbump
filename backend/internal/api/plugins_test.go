package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tlmcguire/fistbump/backend/internal/plugins"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func TestPluginCatalogLifecycle(t *testing.T) {
	s := newTestServer(t, &fakeFetcher{})
	official := plugins.Official().Plugins[0]
	update := official
	update.Version = "1.1.0"
	update.Commands = []plugins.Command{{ID: "home", Label: "Open Home from plugin", View: "home"}}
	remote := plugins.Catalog{SchemaVersion: 1, Plugins: []plugins.Manifest{update}}
	s.pluginCatalogHTTP = &http.Client{Transport: discoveryFeedTransport(func(req *http.Request) (*http.Response, error) {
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
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"version":"1.1.0"`) {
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
