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

  //A saved value reduced to its valid shape: three lists of unique id strings. Anything else is the default.
  const normalize = value => {
    const v = value && typeof value === "object" && !Array.isArray(value) ? value : {};
    return {order: cleanIds(v.order), hidden: cleanIds(v.hidden), pinned: cleanIds(v.pinned)};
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
    return {order: [...pinned, ...rest], hidden: order.filter(id => s.hidden.includes(id)), pinned};
  }

  //true when the layout is the default one, so the pref can be stored empty
  const isDefault = (layout, known = cards.map(c => c.id)) => {
    const r = resolve(layout, known);
    return !r.hidden.length && !r.pinned.length && r.order.every((id, i) => id === known[i]);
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

  return {register, list, get, normalize, resolve, isDefault, toPref, move, moveTo, setPinned, setHidden};
})();
