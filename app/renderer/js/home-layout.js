// The Home layout: a registry of Home cards with stable ids, and the pure rules that merge a saved layout with
// the cards this version has. The saved layout is one pref, {order, hidden, pinned}, lists of card ids. Unknown ids
// are ignored, a card a newer version adds appears at its default position, and nothing is listed twice, so an
// upgrade never loses or duplicates a card. An empty layout is the default order: nothing changes until the person
// edits it.
//
// Other code adds a card without touching this file:
//   window.HomeLayout.register({id: "goal", label: "Weekly goal", after: "week", build: ({state}) => element});
// Cards Home builds itself (the built-ins) need no build function; `after` picks the default position.
window.HomeLayout = (() => {
  const MAX_IDS = 60;
  const SCALE_STEPS = [0.75, 0.875, 1, 1.125, 1.25];
  const cards = []; // [{id, label, after, build, pin}] in default order

  const cleanIds = value => {
    const out = [];
    if (!Array.isArray(value)) return out;
    for (const id of value) {
      if (typeof id === "string" && id && id.length <= 64 && !out.includes(id)) out.push(id);
      if (out.length >= MAX_IDS) break;
    }
    return out;
  };

  //A scale is a small, bounded set of visual sizes. Keep the old pref shape when every card is
  //at the default size, so layouts saved by older versions need no migration.
  const scaleNumber = value => {
    if (typeof value !== "number" && typeof value !== "string") return 1;
    const n = Number(value);
    return SCALE_STEPS.includes(n) ? n : 1;
  };
  const cleanScales = value => {
    const out = {};
    if (!value || typeof value !== "object" || Array.isArray(value)) return out;
    for (const [id, raw] of Object.entries(value).slice(0, MAX_IDS)) {
      if (typeof id !== "string" || !id || id.length > 64) continue;
      const scale = scaleNumber(raw);
      if (scale !== 1) out[id] = scale;
    }
    return out;
  };
  const withScales = (layout, value) => {
    const scales = cleanScales(value);
    const next = {...layout};
    if (Object.keys(scales).length) next.scales = scales;
    else delete next.scales;
    return next;
  };

  //A saved value reduced to its valid shape: lists of unique ids and, only when needed, a scale map.
  const normalize = value => {
    const v = value && typeof value === "object" && !Array.isArray(value) ? value : {};
    const out = {order: cleanIds(v.order), hidden: cleanIds(v.hidden), pinned: cleanIds(v.pinned)};
    const scales = cleanScales(v.scales);
    if (Object.keys(scales).length) out.scales = scales;
    return out;
  };

  //Adds a card, or updates one with the same id. `after` is the id it follows by default (else it goes last).
  function register(card) {
    if (!card || typeof card.id !== "string" || !card.id) return;
    const entry = {pin: true, ...card};
    const at = cards.findIndex(c => c.id === entry.id);
    if (at >= 0) {
      cards[at] = {...cards[at], ...entry};
      return;
    }
    const anchor = entry.after ? cards.findIndex(c => c.id === entry.after) : -1;
    if (anchor >= 0) {
      //after the anchor and any cards already placed behind it, so cards sharing an anchor keep their register order
      let i = anchor + 1;
      while (i < cards.length && cards[i].after === entry.after) i++;
      cards.splice(i, 0, entry);
    } else cards.push(entry);
  }

  const list = () => cards.map(c => ({...c}));
  const get = id => cards.find(c => c.id === id) || null;
  function unregister(id) {
    const at = cards.findIndex(c => c.id === id);
    if (at < 0) return false;
    cards.splice(at, 1);
    return true;
  }

  //The layout to show: {order, hidden, pinned} where order holds every known card once, pinned ones first.
  //`known` is the default order of ids (the registry's, unless a test passes its own).
  function resolve(saved, known = cards.map(c => c.id)) {
    const s = normalize(saved);
    const have = new Set(known);
    const order = s.order.filter(id => have.has(id));
    //a card missing from the saved order goes after the card that precedes it by default
    known.forEach((id, i) => {
      if (order.includes(id)) return;
      let at = 0;
      for (let j = i - 1; j >= 0; j--) {
        const p = order.indexOf(known[j]);
        if (p >= 0) {
          at = p + 1;
          break;
        }
      }
      order.splice(at, 0, id);
    });
    const pinned = order.filter(id => s.pinned.includes(id));
    const rest = order.filter(id => !pinned.includes(id));
    const scales = cleanScales(s.scales);
    for (const id of Object.keys(scales)) if (!have.has(id)) delete scales[id];
    const out = {order: [...pinned, ...rest], hidden: order.filter(id => s.hidden.includes(id)), pinned};
    if (Object.keys(scales).length) out.scales = scales;
    return out;
  }

  //true when the layout is the default one, so the pref can be stored empty
  const isDefault = (layout, known = cards.map(c => c.id)) => {
    const r = resolve(layout, known);
    return !r.hidden.length && !r.pinned.length && !Object.keys(r.scales || {}).length && r.order.every((id, i) => id === known[i]);
  };

  //The pref to store for a layout: empty when it matches the default.
  const toPref = (layout, known = cards.map(c => c.id)) => {
    const r = resolve(layout, known);
    return isDefault(r, known) ? {order: [], hidden: [], pinned: []} : r;
  };

  //Pure edits. Each takes a resolved layout and returns a new one (or the same one when nothing can move).
  function move(layout, id, delta) {
    const at = layout.order.indexOf(id);
    const to = at + delta;
    if (at < 0 || to < 0 || to >= layout.order.length) return layout;
    //a pinned card stays among the pinned, a free one below them
    const pinnedCount = layout.pinned.length;
    const isPinned = layout.pinned.includes(id);
    if (isPinned ? to >= pinnedCount : to < pinnedCount) return layout;
    const order = [...layout.order];
    order.splice(to, 0, order.splice(at, 1)[0]);
    return {...layout, order};
  }
  function moveTo(layout, id, to) {
    const at = layout.order.indexOf(id);
    if (at < 0) return layout;
    return move(layout, id, Math.max(0, Math.min(layout.order.length - 1, to)) - at);
  }
  function setPinned(layout, id, on) {
    if (!layout.order.includes(id) || layout.pinned.includes(id) === on) return layout;
    const pinned = on ? [id, ...layout.pinned] : layout.pinned.filter(p => p !== id);
    //pinned cards lead; a card just pinned goes to the very top, one just unpinned to the top of the free cards
    const rest = layout.order.filter(c => !pinned.includes(c));
    return {...layout, pinned, order: [...pinned, ...rest]};
  }
  function setHidden(layout, id, hide) {
    if (!layout.order.includes(id) || layout.hidden.includes(id) === hide) return layout;
    return {...layout, hidden: hide ? [...layout.hidden, id] : layout.hidden.filter(h => h !== id)};
  }

  const scaleOf = (layout, id) => layout.scales?.[id] || 1;
  function setScale(layout, id, value) {
    if (!layout.order.includes(id)) return layout;
    const scale = (typeof value === "number" || typeof value === "string") ? Number(value) : NaN;
    if (!SCALE_STEPS.includes(scale) || scaleOf(layout, id) === scale) return layout;
    const scales = {...(layout.scales || {})};
    if (scale === 1) delete scales[id]; else scales[id] = scale;
    return withScales({...layout}, scales);
  }
  function scaleBy(layout, id, delta) {
    const at = SCALE_STEPS.indexOf(scaleOf(layout, id));
    const to = Math.max(0, Math.min(SCALE_STEPS.length - 1, at + Math.sign(delta)));
    return setScale(layout, id, SCALE_STEPS[to]);
  }

  //Suggested layouts: named arrangements over the registry. resolve() keeps only the cards this
  //version and profile actually have, so a suggestion never promises a card that isn't there, and the
  //greeting leads every one of them because it holds the page's heading.
  const PRESETS = [
    {id: "default", label: "The default", blurb: "How Home is arranged today."},
    {id: "daily", label: "Daily flow", blurb: "The week and today first, with the pipeline and matches behind them.", order: ["hero", "week", "agenda", "pipe", "matches", "goal", "activity", "scene"]},
    {id: "focus", label: "Focus", blurb: "Today, the pipeline and the matches; the rest out of sight.", order: ["hero", "agenda", "pipe", "matches", "week", "goal", "scene"], hidden: ["activity"]},
    {id: "overview", label: "Big picture", blurb: "The pipeline and the matches lead; everything else follows.", order: ["hero", "pipe", "matches", "week", "goal", "agenda", "activity", "scene"]},
    {id: "quiet", label: "Quiet", blurb: "Just the greeting, today and the week.", order: ["hero", "agenda", "week", "scene"], hidden: ["activity", "goal", "pipe", "matches"]},
  ];

  //The layout a suggestion produces over the cards present now.
  function presetLayout(preset, known = cards.map(c => c.id)) {
    const p = PRESETS.find(x => x.id === (preset?.id || preset));
    if (!p || !p.order) return resolve(null, known);
    const have = new Set(known);
    const order = p.order.filter(id => have.has(id));
    for (const id of known) if (!order.includes(id)) order.push(id);
    return {order, hidden: (p.hidden || []).filter(id => have.has(id)), pinned: []};
  }

  return {register, unregister, list, get, normalize, resolve, isDefault, toPref, move, moveTo, setPinned, setHidden,
    SCALE_STEPS, scaleOf, setScale, scaleBy, PRESETS, presetLayout};
})();
