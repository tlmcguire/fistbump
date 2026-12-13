window.SearchProfiles = {
  open(current, apply, describe) {
    const {el} = window.ResumeBuilder;
    const request = window.FistBumpAPI.request;
    const api = window.api.searchProfiles;
    if (!api || document.querySelector("dialog.search-profiles[open]")) return;

    const selected = el("select", {"aria-label": "Saved search profile"});
    const profileName = el("input", {type: "text", maxlength: 120, placeholder: "e.g. Charleston security", "aria-label": "Profile name"});
    const details = el("p", {class: "hint"});
    const status = el("p", {role: "status", text: "Loading profiles…"});
    const load = el("button", {type: "button", class: "primary"}, "Load filters");
    const save = el("button", {type: "button"}, "Save current filters as new");
    const update = el("button", {type: "button"}, "Replace with current filters");
    const remove = el("button", {type: "button"}, "Delete profile");
    const close = el("button", {type: "button", onclick: () => dialog.close()}, "Close");
    const dialog = el("dialog", {class: "ask search-profiles", "aria-labelledby": "search-profiles-title"},
      el("h2", {id: "search-profiles-title", text: "Search profiles"}),
      el("label", {}, "Saved profile", selected), details,
      el("div", {class: "setting-actions"}, load, remove),
      el("label", {}, "Name for the current filters", profileName),
      el("div", {class: "setting-actions"}, save, update),
      status, el("div", {class: "ask-actions"}, close));
    let profiles = [];
    let busy = true;
    const selectedProfile = () => profiles.find(profile => profile.id === Number(selected.value));
    const fieldsOf = profile => JSON.parse(profile.query_json);
    const sync = () => {
      const profile = selectedProfile();
      const validName = Boolean(profileName.value.trim());
      selected.disabled = profileName.disabled = busy;
      load.disabled = remove.disabled = busy || !profile;
      save.disabled = busy || !validName;
      update.disabled = busy || !profile || !validName;
    };
    const describeSelection = () => {
      const profile = selectedProfile();
      profileName.value = profile?.name || "";
      details.textContent = "";
      if (profile) {
        const parts = describe(fieldsOf(profile));
        details.textContent = [parts.title, ...parts.details].filter(Boolean).join(" · ");
      }
      sync();
    };
    const refresh = async (id = null) => {
      profiles = await request(() => api.list());
      selected.replaceChildren(el("option", {value: "", text: "Choose a profile"}),
        ...profiles.map(profile => el("option", {value: profile.id, text: profile.name})));
      if (id) selected.value = String(id);
      describeSelection();
    };
    const persist = async operation => {
      if (busy) return;
      busy = true;
      sync();
      try {
        const profile = await operation();
        await refresh(profile?.id);
        status.textContent = profile ? "Profile saved." : "Profile deleted.";
      } catch (error) {
        status.textContent = error.message;
      } finally {
        busy = false;
        sync();
      }
    };
    const input = () => ({name: profileName.value, query: current});
    selected.addEventListener("change", describeSelection);
    profileName.addEventListener("input", sync);
    load.addEventListener("click", () => {
      const profile = selectedProfile();
      if (!profile) return;
      dialog.close();
      apply(fieldsOf(profile));
    });
    save.addEventListener("click", () => persist(() => request(() => api.create(input()))));
    update.addEventListener("click", () => {
      const profile = selectedProfile();
      if (profile) persist(() => request(() => api.update(profile.id, {...input(), version: profile.version})));
    });
    remove.addEventListener("click", async () => {
      const profile = selectedProfile();
      if (!profile || busy) return;
      const confirmed = await window.UI.ask(`Delete the search profile “${profile.name}”?`,
        {title: "Delete search profile", confirm: "Delete profile", danger: true});
      if (!confirmed || !dialog.open) return;
      persist(async () => { await request(() => api.delete(profile.id)); });
    });
    dialog.addEventListener("close", () => dialog.remove(), {once: true});
    document.body.append(dialog);
    sync();
    dialog.showModal();
    refresh().then(() => {
      status.textContent = profiles.length ? "" : "Save the current Find filters to create your first profile.";
    }).catch(error => {
      status.textContent = error.message;
    }).finally(() => {
      busy = false;
      sync();
    });
  },
};
