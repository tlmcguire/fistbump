// Career tracks (item 52): a named lineage of saved resumes, such as "Backend" or "Platform lead". The active
// track (the resume.active_track setting) decides which saved versions the Resume view lists, which resumes the
// Tailor "Based on" list offers and which tailored resumes the Library shows. Track 1 is the default and holds
// everything saved before tracks existed.
window.Tracks = (() => {
  const DEFAULT = 1;
  const api = () => window.FistBumpAPI;
  let activeId = DEFAULT;
  let cache = null;
  const listeners = new Set();

  const refresh = async () => {
    const [tracks, settings] = await Promise.all([api().tracks.list(), api().settings.get()]);
    cache = tracks || [];
    const want = Number(settings?.["resume.active_track"]) || DEFAULT;
    activeId = cache.some(t => t.id === want) ? want : DEFAULT;
    return cache;
  };
  const ready = async () => { if (!cache) { try { await refresh(); } catch { cache = []; } } return cache; };

  const setActive = async id => {
    await ready();
    activeId = cache.some(t => t.id === id) ? id : DEFAULT;
    await api().settings.put({"resume.active_track": activeId});
    for (const fn of listeners) fn(activeId);
  };

  //The id to filter by, or undefined while only the default track exists (then nothing is scoped).
  const filterId = async () => { const tracks = await ready(); return tracks.length > 1 ? activeId : undefined; };

  //A small picker: the track select plus New, Rename and Remove. onChange runs after the active track changes.
  const mount = async (host, onChange) => {
    const {el, fill} = window.DomHelpers;
    await ready();
    const say = el("span", {class: "ink-2 tracks-say", role: "status"});
    const draw = () => {
      const select = el("select", {class: "tracks-select", "aria-label": "Career track"},
        cache.map(t => el("option", {value: String(t.id), text: `${t.name} (${t.resume_count})`})));
      select.value = String(activeId);
      select.addEventListener("change", async () => { await setActive(Number(select.value)); draw(); onChange?.(activeId); });
      const form = el("form", {class: "tracks-form", hidden: true});
      const name = el("input", {type: "text", maxlength: "60", "aria-label": "Track name", placeholder: "Track name", required: true});
      let mode = "new";
      const ask = (kind, value = "") => { mode = kind; name.value = value; form.hidden = false; name.focus(); name.select(); };
      form.append(name, el("button", {type: "submit", class: "primary", text: "Save"}),
        el("button", {type: "button", text: "Cancel", onclick: () => { form.hidden = true; say.textContent = ""; }}));
      form.addEventListener("submit", async event => {
        event.preventDefault();
        try {
          if (mode === "new") {
            const t = await api().tracks.create({name: name.value});
            await refresh();
            await setActive(t.id);
            say.textContent = `Created "${t.name}" with your current master resume as its first version.`;
          } else {
            await api().tracks.rename(activeId, name.value);
            await refresh();
            say.textContent = "Renamed.";
          }
          draw();
          onChange?.(activeId);
        } catch (error) { say.textContent = error.message; }
      });
      const remove = el("button", {type: "button", class: "quiet", text: "Remove", disabled: activeId === DEFAULT,
        title: "Removes the track. Its saved versions move to the default track."});
      let armed = false;
      remove.addEventListener("click", async () => {
        if (!armed) { armed = true; remove.textContent = "Confirm remove"; return; }
        try {
          await api().tracks.delete(activeId);
          await refresh();
          draw();
          onChange?.(activeId);
        } catch (error) { say.textContent = error.message; armed = false; remove.textContent = "Remove"; }
      });
      fill(host, el("div", {class: "tracks"},
        el("label", {class: "tracks-label"}, el("span", {text: "Career track"}), select),
        el("button", {type: "button", class: "quiet", text: "New track", onclick: () => ask("new")}),
        el("button", {type: "button", class: "quiet", text: "Rename", disabled: activeId === DEFAULT, onclick: () => ask("rename", cache.find(t => t.id === activeId)?.name)}),
        remove, form, say));
    };
    draw();
  };

  return {mount, setActive, filterId, refresh, ready, onChange: fn => { listeners.add(fn); return () => listeners.delete(fn); },
    active: async () => { await ready(); return activeId; }, DEFAULT};
})();
