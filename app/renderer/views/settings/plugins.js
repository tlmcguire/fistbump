// Plugin manifests contain bounded data. Commands become calls to existing app entry points.
window.PluginSettings = {
  async loadCommands() {
    const api = window.api?.plugins;
    if (!api) return [];
    const installed = await window.FistBumpAPI.request(() => api.list());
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
      manifest.commands.map(command => ({
        id: `plugin:${manifest.id}:${command.id}`, label: command.label,
        words: [manifest.name, ...(command.keywords || [])].join(" "),
        detail: manifest.name,
        go: command.preset ? app => {
          app.openTab("tab-find");
          window.JobParser.applyPluginPreset(command.preset);
        } : views[command.view],
      })).filter(command => typeof command.go === "function"));
  },

  mount(api) {
    if (!api) return;
    const {el} = window.ResumeBuilder;
    const request = window.FistBumpAPI.request;
    const root = document.getElementById("plugin-manager");
    const installedList = el("ul", {class: "plugin-list"});
    const catalogList = el("ul", {class: "plugin-list"});
    const catalogQuery = el("input", {type: "search", placeholder: "Search plugins", "aria-label": "Search plugin catalog"});
    catalogQuery.addEventListener("input", () => render());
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
    const row = (manifest, actions, origin = "catalog") => {
      const official = origin === "catalog" && catalog.official.includes(manifest.id) && manifest.publisher === "Fistbump";
      return el("li", {class: "setting"},
        el("div", {class: "setting-text"},
          el("strong", {text: manifest.name}),
          el("p", {text: [manifest.publisher, manifest.version, official ? "Official" : ""].filter(Boolean).join(" · ")}),
          el("p", {text: manifest.description}),
          el("details", {}, el("summary", {text: "Commands"}),
            el("ul", {}, manifest.commands.map(command => el("li", {text: command.label}))))),
        el("div", {class: "plugin-actions"}, actions));
    };
    const install = manifest => action(() => api.install({id: manifest.id, version: manifest.version}), `${manifest.name} installed.`);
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
        const update = origin === "catalog" && latest && isNewer(latest.version, manifest.version)
          ? el("button", {type: "button", class: "primary", "aria-label": `Update ${manifest.name} to ${latest.version}`,
            onclick: () => action(() => api.install({id: latest.id, version: latest.version}), `Updated to ${latest.version}.`)}, `Update to ${latest.version}`)
          : null;
        return row(manifest, [el("span", {class: "hint", text: [enabled ? "Enabled" : "Disabled", origin === "local" ? "Local import" : "Catalog"].join(" · ")}), update, toggle, remove], origin);
      }));
      if (!installed.length) installedList.append(el("li", {class: "setting", text: "No plugins installed."}));

      const terms = catalogQuery.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
      const releasesShown = catalog.plugins.filter(manifest => {
        const text = [manifest.name, manifest.description, manifest.publisher, ...manifest.commands.map(command => command.label)].join(" ").toLowerCase();
        return terms.every(term => text.includes(term));
      });
      catalogList.replaceChildren(...releasesShown.map(manifest => row(manifest, byID.has(manifest.id)
        ? el("span", {class: "hint", text: "Installed"})
        : el("button", {type: "button", "aria-label": `Install ${manifest.name}`, onclick: () => install(manifest)}, "Install"))));
      if (!releasesShown.length) catalogList.append(el("li", {class: "setting", text: "No matching plugins."}));
    };
    let saving = false;
    async function action(callback, message) {
      if (saving) return;
      saving = true;
      try {
        await request(callback);
        installed = await request(() => api.list());
        render();
        status.textContent = message;
      } catch (error) {
        status.textContent = error.message;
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
      el("h3", {text: "Catalog"}), catalogQuery, catalogList);
    Promise.all([request(() => api.list()), request(() => api.catalog())]).then(([list, bundled]) => {
      installed = list;
      if (!catalog.synced) catalog = bundled;
      render();
    }).catch(error => { status.textContent = error.message; });
    return () => { if (!attempted) syncCatalog(); };
  },
};
