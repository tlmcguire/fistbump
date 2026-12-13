package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/tlmcguire/fistbump/backend/internal/plugins"
	"github.com/tlmcguire/fistbump/backend/internal/store"
)

func (s *Server) pluginsInstalled(w http.ResponseWriter, r *http.Request) error {
	installed, err := s.store.InstalledPlugins(r.Context())
	if err != nil {
		return storeError(err, "Plugins")
	}
	writeJSON(w, http.StatusOK, installed)
	return nil
}

type pluginCatalogResult struct {
	Plugins  []plugins.Manifest `json:"plugins"`
	Official []string           `json:"official"`
	Synced   bool               `json:"synced"`
	Repo     string             `json:"repository"`
	// AppVersion lets the window explain which releases need a newer or older Fistbump.
	AppVersion string `json:"app_version"`
	// Previews maps plugin IDs to small reviewed images as data URIs; the window cannot load remote images.
	Previews map[string]string `json:"previews"`
	// Stats are display-only popularity numbers from the catalog; empty until a refresh succeeds.
	Stats map[string]plugins.Stat `json:"stats"`
}

func (s *Server) loadPluginCatalog(ctx context.Context, sync bool) pluginCatalogResult {
	local := plugins.Official()
	out := pluginCatalogResult{Plugins: local.Plugins, Official: []string{}, Repo: plugins.CatalogRepo, AppVersion: s.version, Previews: map[string]string{}, Stats: s.pluginStatsSnapshot()}
	for _, m := range local.Plugins {
		out.Official = append(out.Official, m.ID)
	}
	if !sync {
		s.attachPreviews(ctx, &out, false)
		return out
	}
	remote, err := plugins.ReadCatalog(ctx, s.pluginCatalogHTTP)
	if err != nil {
		return out
	}
	merged := map[string]plugins.Manifest{}
	for _, m := range local.Plugins {
		merged[m.ID] = m
	}
	for _, m := range remote.Plugins {
		previous, ok := merged[m.ID]
		if !ok || plugins.Newer(m.Version, previous.Version) {
			merged[m.ID] = m
		}
	}
	out.Plugins = make([]plugins.Manifest, 0, len(merged))
	for _, m := range merged {
		out.Plugins = append(out.Plugins, m)
	}
	sort.Slice(out.Plugins, func(i, j int) bool { return out.Plugins[i].ID < out.Plugins[j].ID })
	out.Synced = true
	if stats, err := plugins.ReadStats(ctx, s.pluginCatalogHTTP); err == nil {
		s.pluginStatsMu.Lock()
		s.pluginStats = stats
		s.pluginStatsMu.Unlock()
		out.Stats = stats
	}
	s.attachPreviews(ctx, &out, true)
	return out
}

// attachPreviews fills in preview images. Bundled ones are always available; others are fetched
// from the catalog repository on a refresh and remembered for the session.
func (s *Server) attachPreviews(ctx context.Context, out *pluginCatalogResult, fetch bool) {
	fetched := 0
	for _, m := range out.Plugins {
		if m.Image == "" {
			continue
		}
		key := m.Image + "@" + m.Version
		if cached, ok := s.pluginPreviews.Load(key); ok {
			if uri := cached.(string); uri != "" {
				out.Previews[m.ID] = uri
			}
			continue
		}
		uri := ""
		if m.Publisher == "Fistbump" {
			uri = plugins.BundledPreview(m.Image)
		}
		if uri == "" && fetch && fetched < 40 {
			fetched++
			pctx, cancel := context.WithTimeout(ctx, 6*time.Second)
			got, err := plugins.FetchPreview(pctx, s.pluginCatalogHTTP, m.Image)
			cancel()
			if err != nil {
				continue // retry on the next refresh
			}
			uri = got
		}
		if uri == "" {
			continue
		}
		s.pluginPreviews.Store(key, uri)
		out.Previews[m.ID] = uri
	}
}

func (s *Server) pluginCatalog(w http.ResponseWriter, r *http.Request) error {
	writeJSON(w, http.StatusOK, s.loadPluginCatalog(r.Context(), r.URL.Query().Get("refresh") == "1"))
	return nil
}

func (s *Server) pluginInstall(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ID       string          `json:"id"`
		Version  string          `json:"version"`
		Manifest json.RawMessage `json:"manifest"`
	}
	if err := decodeJSONLimit(w, r, &body, 20<<10); err != nil {
		return err
	}
	ctx := r.Context()
	var manifest plugins.Manifest
	origin := "catalog"
	if len(body.Manifest) > 0 {
		if body.ID != "" || body.Version != "" {
			return validationError("manifest", "Choose a catalog release or import a local manifest.")
		}
		var err error
		manifest, err = plugins.DecodeManifest(body.Manifest)
		if err != nil {
			return validationError("manifest", err.Error())
		}
		origin = "local"
	} else {
		for _, m := range s.loadPluginCatalog(ctx, false).Plugins {
			if m.ID == body.ID && m.Version == body.Version {
				manifest = m
				break
			}
		}
		if manifest.ID == "" {
			catalog := s.loadPluginCatalog(ctx, true)
			if !catalog.Synced {
				return unavailable("The plugin catalog is unavailable. Try again when it can be reached.")
			}
			for _, m := range catalog.Plugins {
				if m.ID == body.ID && m.Version == body.Version {
					manifest = m
					break
				}
			}
		}
		if manifest.ID == "" {
			return conflict("That plugin release has changed. Refresh the catalog before installing.")
		}
	}
	if !plugins.Compatible(manifest, s.version) {
		return conflict("This plugin does not support this version of Fistbump.")
	}
	installed, err := s.store.InstallPlugin(ctx, manifest, origin)
	if errors.Is(err, store.ErrConflict) {
		return conflict("Install a newer release from the same source, or remove the installed plugin before switching sources.")
	}
	if err != nil {
		return storeError(err, "Plugin")
	}
	writeJSON(w, http.StatusOK, installed)
	return nil
}

func (s *Server) pluginToggle(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.Enabled == nil {
		return validationError("enabled", "Choose whether to enable this plugin.")
	}
	item, err := s.store.SetPluginEnabled(r.Context(), r.PathValue("plugin"), *body.Enabled)
	if err != nil {
		return storeError(err, "Plugin")
	}
	writeJSON(w, http.StatusOK, item)
	return nil
}

func (s *Server) pluginRemove(w http.ResponseWriter, r *http.Request) error {
	if err := s.store.RemovePlugin(r.Context(), r.PathValue("plugin")); err != nil {
		return storeError(err, "Plugin")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) pluginStatsSnapshot() map[string]plugins.Stat {
	s.pluginStatsMu.Lock()
	defer s.pluginStatsMu.Unlock()
	out := make(map[string]plugins.Stat, len(s.pluginStats))
	for id, st := range s.pluginStats {
		out[id] = st
	}
	return out
}
