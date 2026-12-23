// The Home "Edit layout" panel (item 86). It lists the Home cards in their current order and gives each one
// Move up, Move down, Pin to top and Hide, all plain buttons, so everything works from the keyboard and each change
// is announced. Dragging a card's grip is an enhancement on top of the same moves. Hidden cards are listed with a
// Restore button, and "Reset to default" puts the original layout back. The layout is one pref (Prefs "homeLayout"),
// merged with the registry by HomeLayout.resolve; this file only draws and edits it.
(() => {
  const {el} = window.DomHelpers;
  const L = () => window.HomeLayout;

  //opts.cards() -> [{id, label, hide}] for the cards Home has now; opts.changed() redraws Home's grid
  function create(opts) {
    let editing = false;
    let flip = false;
    const live = el("p", {class: "visually-hidden", role: "status", "aria-live": "polite"});
    const body = el("div", {class: "home3-layout-body"});
    const host = el("div", {class: "home3-layout-host"}, body, live);

    const cards = () => opts.cards();
    const ids = () => cards().map(c => c.id);
    const label = id => cards().find(c => c.id === id)?.label || id;
    const canHide = id => cards().find(c => c.id === id)?.hide !== false;
    //the layout over the cards present now; saved ids for cards not present are kept when it is stored again
    const current = () => L().resolve(window.Prefs.get("homeLayout"), ids());
    const save = layout => {
      const saved = L().normalize(window.Prefs.get("homeLayout"));
      const present = new Set(ids());
      const next = L().toPref(layout, ids());
      if (next.order.length) {
        next.order.push(...saved.order.filter(id => !present.has(id)));
        next.hidden.push(...saved.hidden.filter(id => !present.has(id)));
        next.pinned.push(...saved.pinned.filter(id => !present.has(id)));
      }
      window.Prefs.set("homeLayout", next);
      opts.changed();
    };
    const say = text => {
      flip = !flip;
      live.textContent = text + (flip ? "\u00a0" : "");
    };

    //focus survives a redraw: by card and action, or an explicit target after a change
    const focusKey = () => {
      const a = document.activeElement;
      return a && body.contains(a) && a.dataset?.act ? `${a.dataset.card || ""}|${a.dataset.act}` : null;
    };
    const focusOn = key => {
      if (!key) return;
      const [card, act] = key.split("|");
      const all = [...body.querySelectorAll("button[data-act]")].filter(b => (b.dataset.card || "") === card && b.dataset.act === act);
      const target = all.find(b => !b.disabled) || null;
      if (target) target.focus();
      else {
        //the button went inactive (the top or bottom): its counterpart takes the focus
        const other = {up: "down", down: "up"}[act];
        body.querySelector(`button[data-card="${CSS.escape(card)}"][data-act="${other}"]:not(:disabled)`)?.focus();
      }
    };

    function draw(focus = focusKey()) {
      const layout = current();
      if (!editing) {
        body.replaceChildren(el("div", {class: "home3-layout-bar"},
          el("button", {type: "button", class: "btn btn-text", id: "home-layout-edit", "aria-expanded": "false", onclick: () => {
            editing = true;
            draw("heading|");
            body.querySelector("h2")?.focus();
          }}, "Edit layout")));
        return;
      }
      const shown = layout.order.filter(id => !layout.hidden.includes(id) || !canHide(id));
      const hidden = layout.hidden.filter(id => canHide(id));
      const total = shown.length;
      const row = (id, i) => {
        const pinned = layout.pinned.includes(id);
        const name = label(id);
        const pinnedShown = shown.filter(x => layout.pinned.includes(x)).length;
        const top = pinned ? 0 : pinnedShown;
        const btn = (act, text, aria, onclick, disabled = false) => el("button", {
          type: "button", class: "btn btn-text home3-layout-act", "data-act": act, "data-card": id,
          "aria-label": `${aria}, ${name}`, disabled, onclick}, text);
        return el("li", {class: ["home3-layout-row", pinned && "pinned"].filter(Boolean).join(" "), "data-card": id},
          el("span", {class: "home3-layout-grip", "aria-hidden": "true", title: "Drag to reorder", onpointerdown: event => drag(event, id)}, "\u22ee\u22ee"),
          el("span", {class: "home3-layout-name"}, el("b", {text: name}), pinned ? el("span", {class: "tag", text: "Pinned"}) : null),
          el("span", {class: "home3-layout-acts"},
            btn("up", "Move up", "Move up", () => move(id, -1), i <= top),
            btn("down", "Move down", "Move down", () => move(id, 1), pinned ? i >= pinnedShown - 1 : i >= shown.length - 1),
            btn("pin", pinned ? "Unpin" : "Pin to top", pinned ? "Unpin" : "Pin to top", () => pin(id, !pinned)),
            canHide(id) ? btn("hide", "Hide", "Hide", () => hide(id)) : null));
      };
      body.replaceChildren(el("section", {class: "paper home3-layout", "aria-labelledby": "home-layout-h", onkeydown: event => {
        if (event.key === "Escape" && !event.defaultPrevented) { event.preventDefault(); done(); }
      }},
        el("div", {class: "paper-head"}, el("h2", {id: "home-layout-h", tabindex: "-1", "data-act": "heading", text: "Edit Home layout"})),
        el("p", {class: "ink-2 home3-layout-note", text: "Move, pin or hide cards. Each change is saved as you make it."}),
        el("ol", {class: "home3-layout-list", "aria-label": "Home cards"}, shown.map(row)),
        el("h3", {class: "home3-layout-sub", text: "Hidden cards"}),
        hidden.length ? el("ul", {class: "home3-layout-hidden", "aria-label": "Hidden cards"}, hidden.map(id => el("li", {class: "home3-layout-row", "data-card": id},
          el("span", {class: "home3-layout-name"}, el("b", {text: label(id)})),
          el("button", {type: "button", class: "btn btn-text home3-layout-act", "data-act": "restore", "data-card": id,
            "aria-label": `Restore, ${label(id)}`, onclick: () => restore(id)}, "Restore"))))
          : el("p", {class: "ink-2 home3-layout-none", text: "No hidden cards."}),
        el("div", {class: "home3-layout-foot"},
          el("button", {type: "button", class: "btn btn-text", "data-act": "reset", id: "home-layout-reset", disabled: L().isDefault(layout, ids()), onclick: reset}, "Reset to default"),
          el("button", {type: "button", class: "btn btn-primary", "data-act": "done", id: "home-layout-done", onclick: done}, "Done"))));
      if (focus === "heading|") body.querySelector("h2")?.focus();
      else focusOn(focus);
    }

    const done = () => {
      editing = false;
      draw(null);
      host.querySelector("#home-layout-edit")?.focus();
    };
    const afterMove = (layout, id) => {
      save(layout);
      const n = layout.order.filter(x => !layout.hidden.includes(x) || !canHide(x));
      say(`Moved ${label(id)} to position ${n.indexOf(id) + 1} of ${n.length}`);
    };
    function move(id, delta) {
      const layout = current();
      //step over hidden cards, so a move always changes what is on the page
      const visible = layout.order.filter(x => !layout.hidden.includes(x) || !canHide(x));
      const target = visible[visible.indexOf(id) + delta];
      if (!target) return;
      afterMove(L().move(layout, id, layout.order.indexOf(target) - layout.order.indexOf(id)), id);
      draw(`${id}|${delta < 0 ? "up" : "down"}`);
    }
    function pin(id, on) {
      save(L().setPinned(current(), id, on));
      say(on ? `Pinned ${label(id)} to the top` : `Unpinned ${label(id)}`);
      draw(`${id}|pin`);
    }
    function hide(id) {
      const before = current().order.filter(x => !current().hidden.includes(x)).indexOf(id);
      save(L().setHidden(current(), id, true));
      say(`Hid ${label(id)}`);
      draw(null);
      const rows = [...body.querySelectorAll(".home3-layout-list .home3-layout-row")];
      (rows[Math.min(before, rows.length - 1)]?.querySelector("[data-act=hide]") || body.querySelector("h2"))?.focus();
    }
    function restore(id) {
      save(L().setHidden(current(), id, false));
      say(`Restored ${label(id)}`);
      draw(null);
      (body.querySelector(`[data-card="${CSS.escape(id)}"] [data-act=up]:not(:disabled)`) || body.querySelector(`[data-card="${CSS.escape(id)}"] [data-act=down]`))?.focus();
    }
    function reset() {
      window.Prefs.set("homeLayout", {order: [], hidden: [], pinned: []});
      opts.changed();
      say("Home layout reset to default");
      draw(null);
      body.querySelector("#home-layout-done")?.focus();
    }

    //Dragging by the grip: the row follows the pointer and lands where it is let go. Esc puts it back.
    function drag(event, id) {
      if (event.button > 0) return;
      const rowEl = event.currentTarget.closest("li");
      const rows = [...body.querySelectorAll(".home3-layout-list .home3-layout-row")];
      const from = rows.indexOf(rowEl);
      if (from < 0) return;
      event.preventDefault();
      const startY = event.clientY;
      const mids = rows.map(r => {
        const b = r.getBoundingClientRect();
        return b.top + b.height / 2;
      });
      let to = from;
      rowEl.classList.add("dragging");
      const over = e => {
        rowEl.style.transform = `translateY(${e.clientY - startY}px)`;
        const y = mids[from] + (e.clientY - startY);
        //the row's new place is the number of other rows whose middle is above the pointer
        to = 0;
        for (let i = 0; i < mids.length; i++) if (i !== from && mids[i] < y) to++;
      };
      const finish = commit => {
        window.removeEventListener("pointermove", over);
        window.removeEventListener("pointerup", up);
        window.removeEventListener("keydown", key, true);
        rowEl.classList.remove("dragging");
        rowEl.style.transform = "";
        if (!commit || to === from) return;
        const layout = current();
        const visible = layout.order.filter(x => !layout.hidden.includes(x) || !canHide(x));
        const target = visible[to];
        const next = L().move(layout, id, layout.order.indexOf(target) - layout.order.indexOf(id));
        if (next === layout) return;
        afterMove(next, id);
        draw(`${id}|up`);
      };
      const up = () => finish(true);
      const key = e => {
        if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); finish(false); }
      };
      window.addEventListener("pointermove", over);
      window.addEventListener("pointerup", up);
      window.addEventListener("keydown", key, true);
    }

    draw(null);
    return {node: host, refresh: () => draw(), isEditing: () => editing};
  }

  window.HomeLayoutEditor = {create};
})();
