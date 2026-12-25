// Search tracks (item 130): group saved searches so each line of search has its own list and count.
// A search in no track belongs to "General", so searches saved before tracks existed need no migration.
window.SearchTracks = (() => {
  const GENERAL = "general";
  let tracks = [], current = "", redraw = () => {};
  const api = () => window.FistBumpAPI.conceptTracks;
  const ids = track => track.search_ids || [];
  const trackOf = id => tracks.find(t => ids(t).includes(id));
  const inTrack = (entry, key) => key === "" ? true : key === GENERAL ? !trackOf(entry.id) : String(trackOf(entry.id)?.id) === key;
  const say = text => window.UI.alert(text);

  async function load() {
    try { tracks = await api().list() || []; } catch { tracks = []; }
    if (current && current !== GENERAL && !tracks.some(t => String(t.id) === current)) current = "";
  }

  async function change(action) {
    try { await action(); } catch (error) { say(error.message); }
    await load();
    redraw();
  }

  //Moves a saved search into one track (or back to General).
  const move = (searchId, key) => change(async () => {
    for (const t of tracks) {
      const has = ids(t).includes(searchId), wants = String(t.id) === key;
      if (has !== wants) await api().update(t.id, {name: t.name, search_ids: wants ? [...ids(t), searchId] : ids(t).filter(i => i !== searchId)});
    }
  });

  function option(value, text) {
    const o = document.createElement("option");
    o.value = value;
    o.textContent = text;
    return o;
  }

  //The bar above the saved searches: which track is shown, and adding or deleting one.
  function bar(host, searches) {
    const select = document.createElement("select");
    select.setAttribute("aria-label", "Search track");
    const count = key => searches.filter(s => inTrack(s, key)).length;
    select.append(option("", `All tracks (${searches.length})`), option(GENERAL, `General (${count(GENERAL)})`),
      ...tracks.map(t => option(String(t.id), `${t.name} (${count(String(t.id))})`)));
    select.value = current;
    select.addEventListener("change", () => { current = select.value; redraw(); });
    const name = document.createElement("input");
    name.type = "text";
    name.placeholder = "New track name";
    name.setAttribute("aria-label", "New track name");
    const add = document.createElement("button");
    add.type = "button";
    add.textContent = "Add track";
    add.addEventListener("click", () => {
      if (!name.value.trim()) return name.focus();
      change(async () => { current = String((await api().create({name: name.value.trim(), search_ids: []})).id); });
    });
    const parts = [select, name, add];
    if (current && current !== GENERAL) {
      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "quiet";
      remove.textContent = "Delete track";
      remove.title = "The saved searches stay";
      remove.addEventListener("click", () => change(() => api().delete(Number(current))));
      parts.push(remove);
    }
    host.replaceChildren(...parts);
  }

  //A select on each saved search to move it between tracks; null until a track exists.
  function picker(entry) {
    if (!tracks.length) return null;
    const select = document.createElement("select");
    select.className = "saved-search-track";
    select.setAttribute("aria-label", `Track for "${entry.name}"`);
    select.append(option("", "General"), ...tracks.map(t => option(String(t.id), t.name)));
    select.value = String(trackOf(entry.id)?.id ?? "");
    select.addEventListener("change", () => move(entry.id, select.value));
    return select;
  }

  return {load, bar, picker, visible: searches => searches.filter(s => inTrack(s, current)), onChange: fn => { redraw = fn; }};
})();
