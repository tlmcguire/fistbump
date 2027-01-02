// Plugin manifests contain bounded data. Commands become calls to existing app entry points.
window.PluginSettings = {
  async loadCommands() {
    const api = window.api?.plugins;
    if (!api) return [];
    const installed = await window.FistBumpAPI.request(() => api.list());
    window.HomeWidgets?.syncPlugins(installed);
    const views = {
      home: app => app.go("home"),
      find: app => app.openTab("tab-find"),
      list: app => app.go("list"),
      tracker: app => app.go("tracker"),
      calendar: app => app.go("calendar"),
      library: app => app.go("library"),
      approvals: () => window.AgentApprovals?.open?.(),
    };
    return installed.filter(plugin => plugin.enabled).flatMap(({manifest}) =>
      (Array.isArray(manifest.commands) ? manifest.commands : []).map(command => ({
        id: `plugin:${manifest.id}:${command.id}`, label: command.label,
        words: [manifest.name, ...(command.keywords || [])].join(" "),
        detail: manifest.name,
        go: command.preset ? app => {
          app.openTab("tab-find");
          window.JobParser.applyPluginPreset(command.preset);
        } : views[command.view],
      })).filter(command => typeof command.go === "function"));
  },

  async loadWidgets() {
    const api = window.api?.plugins;
    if (!api || !window.HomeWidgets) return [];
    const installed = await window.FistBumpAPI.request(() => api.list());
    window.HomeWidgets.syncPlugins(installed);
    return window.HomeWidgets.list().filter(widget => widget.source === "plugin");
  },

  mount(api) {
    if (!api) return;
    const {el} = window.DomHelpers;
    const request = window.FistBumpAPI.request;
    const root = document.getElementById("plugin-manager");
    const installedList = el("ul", {class: "plugin-grid"});
    const catalogList = el("ul", {class: "plugin-grid"});
    const catalogScroll = el("div", {class: "plugin-scroll", tabindex: "0", role: "region", "aria-label": "Plugin catalog"}, catalogList);
    const catalogQuery = el("input", {type: "search", class: "plugin-search", placeholder: "Search plugins", "aria-label": "Search plugin catalog"});
    catalogQuery.addEventListener("input", () => render());
    const select = (label, options) => {
      const control = el("select", {"aria-label": label}, options.map(([value, text]) => el("option", {value, text})));
      control.addEventListener("change", () => render());
      return control;
    };
    const sortBy = select("Sort plugins", [["newest", "Sort: Newest"], ["oldest", "Sort: Oldest"], ["installs", "Sort: Most installed"],
      ["stars", "Sort: Most starred"], ["name", "Sort: Name A to Z"]]);
    const filterOrigin = select("Filter by publisher", [["all", "All publishers"], ["official", "Official"], ["community", "Community"]]);
    const filterStatus = select("Filter by status", [["all", "Any status"], ["available", "Not installed"], ["installed", "Installed"], ["update", "Update available"]]);
    const filterKind = select("Filter by what it adds", [["all", "Any type"], ["view", "Navigation shortcuts"], ["preset", "Search presets"], ["widget", "Home widgets"]]);
    const compatibleOnly = el("input", {type: "checkbox", "aria-label": "Only plugins that work with this version"});
    compatibleOnly.addEventListener("change", () => render());
    const shareInstalls = el("input", {type: "checkbox", class: "switch", role: "switch", id: "plugin-share-installs", checked: !!window.Prefs.get("sharePluginInstalls")});
    shareInstalls.addEventListener("change", () => window.Prefs.set("sharePluginInstalls", shareInstalls.checked));
    const installStats = el("div", {class: "plugin-share"},
      el("label", {for: "plugin-share-installs"}, "Count my plugin installs"),
      shareInstalls,
      el("p", {class: "hint", text: "Off by default. When on, installing a catalog plugin sends only its ID and version, anonymously, so install counts can be shown."}));
    const resultCount = el("p", {class: "plugin-count", role: "status"});
    const toolbar = el("div", {class: "plugin-toolbar"}, catalogQuery, sortBy, filterOrigin, filterStatus, filterKind,
      el("label", {class: "check"}, compatibleOnly, " Works with my version"));
    const notice = el("aside", {class: "plugin-notice", role: "note"},
      el("strong", {text: "Community plugins"}),
      el("p", {text: "Community plugins are made by third parties and aren't officially supported by Fistbump. We review plugins before listing them, but we can't test every combination, so something may break. For help or to report a problem, contact the plugin's author through its GitHub page."}));
    let attempted = false;
    const status = el("p", {role: "status", class: "setting-status"});
    const lookup = el("button", {type: "button", onclick: () => syncCatalog()}, "Check catalog for updates");
    const file = el("input", {type: "file", accept: ".json,application/json", "aria-label": "Import local plugin manifest", hidden: true});
    const importButton = el("button", {type: "button", onclick: () => file.click()}, "Import plugin JSON");
    let installed = [];
    let catalog = {plugins: [], official: [], synced: false};

    const isNewer = (a, b) => {
      const older = b.split(".").map(Number);
      const newer = a.split(".").map(Number);
      const changed = newer.findIndex((part, i) => part !== older[i]);
      return changed >= 0 && newer[changed] > older[changed];
    };
    const appRelease = () => (String(catalog.app_version || "").replace(/^v/, "").match(/^\d+\.\d+\.\d+/) || [""])[0];
    const supports = manifest => {
      const app = appRelease();
      if (!app) return true;
      if (manifest.min_app_version && isNewer(manifest.min_app_version, app)) return false;
      if (manifest.max_app_version && isNewer(app, manifest.max_app_version)) return false;
      return true;
    };
    const supportText = manifest => {
      if (manifest.min_app_version && manifest.max_app_version) return `Fistbump ${manifest.min_app_version} to ${manifest.max_app_version}`;
      if (manifest.max_app_version) return `Fistbump up to ${manifest.max_app_version}`;
      return manifest.min_app_version ? `Fistbump ${manifest.min_app_version} and newer` : "Any Fistbump version";
    };
    // Preview elements are reused across renders so a refresh or filter change never reloads or flashes an image.
    const previews = new Map();
    const preview = (manifest, context) => {
      const src = catalog.previews?.[manifest.id];
      const key = `${context}:${manifest.id}:${src ? 1 : 0}`;
      if (previews.has(key)) return previews.get(key);
      const node = src
        ? el("img", {class: "plugin-preview", src, alt: `Preview of ${manifest.name}`, loading: "lazy", decoding: "async", width: 640, height: 360})
        : el("div", {class: "plugin-preview plugin-preview-empty loaded", "aria-hidden": "true", text: manifest.name.slice(0, 1).toUpperCase()});
      if (src) {
        const show = () => node.classList.add("loaded");
        if (node.complete && node.naturalWidth) show(); else node.addEventListener("load", show, {once: true});
      }
      previews.set(key, node);
      return node;
    };
    const row = (manifest, actions, origin = "catalog", context = "catalog") => {
      const official = origin === "catalog" && catalog.official.includes(manifest.id) && manifest.publisher === "Fistbump";
      const compatible = supports(manifest);
      const stat = catalog.stats?.[manifest.id] || {};
      const count = value => new Intl.NumberFormat(undefined, {notation: "compact"}).format(value);
      const facts = [
        ["Author", manifest.publisher],
        ["Version", manifest.version],
        manifest.released ? ["Released", manifest.released] : null,
        ["Works with", supportText(manifest)],
        Number.isFinite(stat.installs) ? ["Installs", count(stat.installs)] : null,
        Number.isFinite(stat.stars) ? ["Stars", "★ " + count(stat.stars)] : null,
      ].filter(Boolean);
      const label = origin === "local" ? "Local import" : official ? "Official" : "Community";
      const commands = (Array.isArray(manifest.commands) ? manifest.commands : []).filter(item => item && typeof item === "object");
      const widgets = (Array.isArray(manifest.widgets) ? manifest.widgets : []).filter(item => item && typeof item === "object");
      const details = [
        commands.length ? `${commands.length} command${commands.length === 1 ? "" : "s"}` : "",
        widgets.length ? `${widgets.length} Home widget${widgets.length === 1 ? "" : "s"}` : "",
      ].filter(Boolean).join(" · ") || "No actions";
      return el("li", {class: "plugin-card"},
        preview(manifest, context),
        el("div", {class: "plugin-body"},
          el("div", {class: "plugin-title"}, el("h4", {text: manifest.name}),
            el("span", {class: `plugin-tag ${origin === "local" ? "local" : official ? "official" : "community"}`, text: label})),
          el("p", {class: "plugin-description", text: manifest.description}),
          el("dl", {class: "plugin-facts"}, facts.flatMap(([term, value]) => [el("dt", {text: term}), el("dd", {text: value})])),
          compatible ? null : el("p", {class: "plugin-warning", role: "note", text: "This release does not support your version of Fistbump."}),
          official ? null : el("p", {class: "plugin-support", text: origin === "local" ? "Imported by you and not reviewed by Fistbump." : "Community plugin. Contact the author for support."}),
          el("details", {}, el("summary", {text: details}),
            el("ul", {class: "plugin-commands"}, [
              ...commands.map(command => el("li", {text: command.label})),
              ...widgets.map(widget => el("li", {text: `${widget.label} · Home widget`})),
            ]))),
        el("div", {class: "plugin-footer"},
          manifest.homepage ? el("a", {href: manifest.homepage, target: "_blank", rel: "noopener noreferrer", "aria-label": `${manifest.name} on GitHub`, text: "GitHub"}) : el("span"),
          el("div", {class: "plugin-actions"}, actions)));
    };
    const install = async manifest => {
      if (!catalog.official.includes(manifest.id)) {
        const ok = await window.UI.ask(`${manifest.name} is a community plugin by ${manifest.publisher}. It isn't officially supported by Fistbump, and we can't test every combination of plugins, so it may break. Contact the author for help.`,
          {title: "Install community plugin", confirm: "Install"});
        if (!ok) return;
      }
      const done = await action(() => api.install({id: manifest.id, version: manifest.version}), `${manifest.name} installed.`);
      // Opt-in and anonymous: only the plugin ID and version are sent, and a failure is ignored.
      if (done && window.Prefs.get("sharePluginInstalls")) {
        Promise.resolve(window.api.relay?.pluginInstall?.({plugin_id: manifest.id, version: manifest.version})).catch(() => {});
      }
    };
    const render = () => {
      const byID = new Map(installed.map(plugin => [plugin.manifest.id, plugin]));
      const releases = new Map(catalog.plugins.map(manifest => [manifest.id, manifest]));
      installedList.replaceChildren(...installed.map(plugin => {
        const {manifest, enabled, origin} = plugin;
        const latest = releases.get(manifest.id);
        const toggle = el("button", {type: "button", "aria-label": `${enabled ? "Disable" : "Enable"} ${manifest.name}`,
          onclick: () => action(() => api.toggle(manifest.id, !enabled), enabled ? "Plugin disabled." : "Plugin enabled.")}, enabled ? "Disable" : "Enable");
        const remove = el("button", {type: "button", "aria-label": `Remove ${manifest.name}`, onclick: async () => {
          const confirmed = await window.UI.ask(`Remove ${manifest.name} from this computer?`,
            {title: "Remove plugin", confirm: "Remove", danger: true});
          if (confirmed) action(() => api.remove(manifest.id), "Plugin removed.");
        }}, "Remove");
        const update = origin === "catalog" && latest && isNewer(latest.version, manifest.version) && supports(latest)
          ? el("button", {type: "button", class: "primary", "aria-label": `Update ${manifest.name} to ${latest.version}`,
            onclick: () => action(() => api.install({id: latest.id, version: latest.version}), `Updated to ${latest.version}.`)}, `Update to ${latest.version}`)
          : null;
        return row(manifest, [el("span", {class: "hint", text: [enabled ? "Enabled" : "Disabled", origin === "local" ? "Local import" : "Catalog"].join(" · ")}), update, toggle, remove], origin, "installed");
      }));
      if (!installed.length) installedList.append(el("li", {class: "plugin-empty", text: "No plugins installed. Pick one from the catalog below."}));

      const terms = catalogQuery.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
      const isOfficial = manifest => catalog.official.includes(manifest.id) && manifest.publisher === "Fistbump";
      const number = (manifest, key) => Number.isFinite(catalog.stats?.[manifest.id]?.[key]) ? catalog.stats[manifest.id][key] : -1;
      const compare = {
        newest: (x, y) => (y.released || "").localeCompare(x.released || "") || x.name.localeCompare(y.name),
        oldest: (x, y) => (x.released || "9").localeCompare(y.released || "9") || x.name.localeCompare(y.name),
        installs: (x, y) => number(y, "installs") - number(x, "installs") || x.name.localeCompare(y.name),
        stars: (x, y) => number(y, "stars") - number(x, "stars") || x.name.localeCompare(y.name),
        name: (x, y) => x.name.localeCompare(y.name),
      }[sortBy.value];
      const releasesShown = catalog.plugins.filter(manifest => {
        const text = [manifest.name, manifest.description, manifest.publisher, manifest.homepage || "",
          ...(Array.isArray(manifest.commands) ? manifest.commands : []).map(command => command.label),
          ...(Array.isArray(manifest.widgets) ? manifest.widgets : []).map(widget => widget.label)].join(" ").toLowerCase();
        const mine = byID.get(manifest.id);
        const update = mine && mine.origin === "catalog" && isNewer(manifest.version, mine.manifest.version);
        return terms.every(term => text.includes(term))
          && (filterOrigin.value === "all" || (filterOrigin.value === "official") === isOfficial(manifest))
          && (filterStatus.value === "all" || (filterStatus.value === "installed" ? !!mine : filterStatus.value === "available" ? !mine : update))
          && (filterKind.value === "all" || (filterKind.value === "widget" ? (Array.isArray(manifest.widgets) ? manifest.widgets.length : 0) > 0
            : (Array.isArray(manifest.commands) ? manifest.commands : []).some(command => (filterKind.value === "view" ? command.view : command.preset))))
          && (!compatibleOnly.checked || supports(manifest));
      }).sort(compare);
      resultCount.textContent = `${releasesShown.length} of ${catalog.plugins.length} plugins`;
      catalogList.replaceChildren(...releasesShown.map(manifest => row(manifest, byID.has(manifest.id)
        ? el("span", {class: "hint", text: "Installed"})
        : el("button", {type: "button", "aria-label": `Install ${manifest.name}`, disabled: !supports(manifest), onclick: () => install(manifest)}, "Install"))));
      if (!releasesShown.length) catalogList.append(el("li", {class: "plugin-empty", text: "No matching plugins."}));
    };
    let saving = false;
    async function action(callback, message) {
      if (saving) return;
      saving = true;
      try {
        await request(callback);
        installed = await request(() => api.list());
        window.HomeWidgets?.syncPlugins(installed);
        render();
        status.textContent = message;
        return true;
      } catch (error) {
        status.textContent = error.message;
        return false;
      } finally {
        saving = false;
      }
    }
    async function syncCatalog() {
      if (lookup.disabled) return;
      attempted = true;
      lookup.disabled = true;
      status.textContent = "Checking the catalog…";
      try {
        const next = await request(() => api.catalog(true));
        if (next.synced || !catalog.synced) catalog = next;
        render();
        status.textContent = next.synced ? "Catalog refreshed." : "The online catalog is unavailable. Built-in releases are available.";
      } catch (error) {
        status.textContent = error.message;
      } finally {
        lookup.disabled = false;
      }
    }
    file.addEventListener("change", async () => {
      const chosen = file.files[0];
      file.value = "";
      if (!chosen) return;
      if (chosen.size > 16 * 1024) {
        status.textContent = "Choose a JSON manifest under 16 KiB.";
        return;
      }
      try {
        const manifest = JSON.parse(await chosen.text());
        await action(() => api.install({manifest}), "Local plugin installed.");
      } catch (error) {
        status.textContent = error.message;
      }
    });

    root.replaceChildren(
      el("div", {class: "setting-actions"}, lookup, importButton, file,
        el("a", {href: "https://github.com/tlmcguire/fistbump-plugins", target: "_blank", rel: "noopener noreferrer", text: "Submit a plugin"})),
      status, el("h3", {text: "Installed"}), installedList,
      el("h3", {text: "Catalog"}), installStats, notice, toolbar, resultCount, catalogScroll);
    Promise.all([request(() => api.list()), request(() => api.catalog())]).then(([list, bundled]) => {
      installed = list;
      window.HomeWidgets?.syncPlugins(installed);
      if (!catalog.synced) catalog = bundled;
      render();
    }).catch(error => { status.textContent = error.message; });
    return () => { if (!attempted) syncCatalog(); };
  },
};
