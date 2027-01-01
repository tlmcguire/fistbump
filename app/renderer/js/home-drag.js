// Drag-to-reorder for a list of cards, so any view can become modular without owning the mechanics.
// A view enables dragging (Home jiggles its grid while its rearrange mode is on); while it does, each
// direct child can be dragged by its body (never by its buttons or links), rides under the pointer, and
// the other cards settle around it with one FLIP pass. A dashed destination follows the open slot, so
// the person can see where the card will land before letting go. Escape puts the drag back where it
// started; a plain click does nothing. The module knows nothing about Home: it reorders DOM children
// that carry a data-card and reports the new order, and the view saves it.
window.HomeDrag = (() => {
  const THRESHOLD = 6; //a press has to become a movement before it becomes a drag
  const flipTokens = new WeakMap();
  const flipTimers = new WeakMap();
  let beginFn = null; //the live container's begin, for a view handing a held gesture into a drag
  let cancelFn = null; //the live container's cancel, so exiting jiggle always aborts an armed drag

  //FLIP: measure the children, mutate the DOM, then let each child travel from where it was to where
  //it is. Under Reduce motion the mutation simply happens. skip is a child that moves by other means
  //(the one under the pointer) and must not be pulled along by this pass.
  function flip(container, mutate, ms = 240, skip = null) {
    if (!window.UI?.fullMotion?.()) { mutate(); return; }
    const before = new Map([...container.children].filter(k => k.dataset.card).map(k => [k, k.getBoundingClientRect()]));
    mutate();
    //Read every destination before writing any inverted transform. Reading one card after writing
    //another forces a synchronous layout for every card in the row.
    const moves = [];
    for (const k of container.children) {
      if (!k.dataset.card || k === skip) continue;
      const b = before.get(k);
      if (!b) continue;
      const a = k.getBoundingClientRect();
      const dx = b.left - a.left;
      const dy = b.top - a.top;
      if (dx || dy) moves.push({k, dx, dy});
    }
    if (!moves.length) return;
    for (const {k, dx, dy} of moves) {
      const prevTimer = flipTimers.get(k);
      if (prevTimer) { clearTimeout(prevTimer); flipTimers.delete(k); }
      k.style.transition = "none";
      k.style.transform = `translate(${dx}px, ${dy}px)`;
    }
    void container.offsetWidth; //one shared layout flush starts every inverted place together
    for (const {k} of moves) {
      const token = (flipTokens.get(k) || 0) + 1;
      flipTokens.set(k, token);
      k.style.transition = `transform ${ms}ms var(--ease-settle)`;
      k.style.transform = "";
      //Clear the inline transition when the transition ends, with a timeout fallback in case
      //transitionend never fires (element removed, transform interrupted, reduced-motion toggled).
      //Guard by generation token so an older pass can never clear a newer in-flight transition.
      const cleanup = () => {
        if (flipTokens.get(k) !== token) return;
        const timer = flipTimers.get(k);
        if (timer) { clearTimeout(timer); flipTimers.delete(k); }
        k.style.transition = "";
      };
      k.addEventListener("transitionend", cleanup, { once: true });
      flipTimers.set(k, setTimeout(cleanup, ms + 50));
    }
  }

  //opts: {canDrag: () => bool, order: () => [ids], onDrop: (ids) => void, onCancel: () => void}
  function attach(container, opts) {
    let drag = null;
    let zone = null;
    let zoneKey = "";
    const stop = () => {
      if (drag?.frame) { cancelAnimationFrame(drag.frame); drag.frame = 0; }
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      window.removeEventListener("pointercancel", cancel);
      window.removeEventListener("keydown", key, true);
    };
    const hideZone = () => {
      container.classList.remove("layout-drop-zones");
      zoneKey = "";
      if (zone) zone.hidden = true;
    };
    const invalidateZone = () => { zoneKey = ""; };
    window.addEventListener("resize", invalidateZone, {passive: true});
    window.addEventListener("scroll", invalidateZone, {capture: true, passive: true});
    const showZone = (others, at) => {
      if (!others.length) { hideZone(); return; }
      const key = `${at}:${others.map(c => c.dataset.card).join(",")}`;
      if (zone?.isConnected && !zone.hidden && zoneKey === key) return;
      zoneKey = key;
      if (!zone || !zone.isConnected) {
        zone = document.createElement("div");
        zone.className = "home3-drop-zone";
        zone.setAttribute("aria-hidden", "true");
        zone.append(document.createElement("span"));
        container.append(zone);
      }
      const index = Math.max(0, Math.min(at, others.length - 1));
      const target = others[index];
      const r = target.getBoundingClientRect();
      const parent = container.getBoundingClientRect();
      zone.hidden = false;
      zone.dataset.dropIndex = String(at);
      zone.classList.toggle("at-end", at >= others.length);
      zone.firstElementChild.textContent = at >= others.length ? "Drop at end" : "Drop here";
      zone.style.left = `${r.left - parent.left}px`;
      zone.style.top = `${r.top - parent.top}px`;
      zone.style.width = `${r.width}px`;
      zone.style.height = `${r.height}px`;
    };

    function update(pointer) {
      if (!drag || !pointer) return;
      if (!opts.canDrag()) { cancel(); return; }
      const dx = pointer.clientX - drag.startX;
      const dy = pointer.clientY - drag.startY;
      if (!drag.active) {
        if (Math.hypot(dx, dy) < THRESHOLD) return;
        drag.active = true;
        drag.card.classList.add("dragging");
        //A scaled card has a different visual and layout rectangle. Hold it at 100% while it rides
        //under the pointer, then restore the saved scale when it lands or is cancelled.
        drag.card.style.scale = "1";
        document.body.classList.add("layout-dragging");
        container.classList.add("layout-drop-zones");
      }
      const card = drag.card;
      const vx = pointer.clientX - drag.grabDX;
      const vy = pointer.clientY - drag.grabDY;
      //Read the card and every candidate slot before writing the pointer-follow transform. The old
      //order wrote first and then read offsetLeft/offsetTop and all the rectangles back, forcing a
      //synchronous layout on every pointer move.
      const others = [...container.children].filter(c => c !== card && drag.visible.has(c));
      const rects = others.map(k => [k, k.getBoundingClientRect()]);
      //offsetLeft/offsetTop are relative to the grid, but pointer coordinates are viewport-relative.
      //Include the grid origin (and therefore its scroll position) or a scrolled drag jumps by the
      //grid's offset instead of following the pointer.
      const parent = container.getBoundingClientRect();
      const cardLeft = parent.left + card.offsetLeft;
      const cardTop = parent.top + card.offsetTop;
      //The open slot is the number of other cards whose centre lies before the pointer, in reading
      //order: whole rows compare vertically, cards inside a row compare horizontally. Hidden cards
      //and non-card children have no place to be read against, so they sit out the drag.
      let at = 0;
      for (const [, r] of rects) {
        const midY = r.top + r.height / 2;
        const midX = r.left + r.width / 2;
        const sameRow = Math.abs(pointer.clientY - midY) < r.height / 2;
        if (sameRow ? midX < pointer.clientX : midY < pointer.clientY) at++;
      }
      //Keep pinned cards inside the pinned band and free cards below it so the drop zone never
      //promises a reorder that saveLayout/resolve will silently revert.
      const pinnedCount = opts.pinnedCount ? opts.pinnedCount() : 0;
      if (pinnedCount > 0) {
        const isPinned = opts.isPinned ? opts.isPinned(drag.id) : false;
        at = isPinned ? Math.min(at, Math.max(0, pinnedCount - 1)) : Math.max(at, Math.min(pinnedCount, others.length));
      }
      const want = [...others.slice(0, at), card, ...others.slice(at)];
      const curVis = [...container.children].filter(c => drag.visible.has(c));
      const reorder = want.some((c, i) => c !== curVis[i]);
      if (!reorder) showZone(others, at);
      //The dragged card rides under the pointer: its visual place is the pointer minus where it was
      //grabbed, using the layout position measured above so no geometry is read after this write.
      card.style.transform = `translate(${vx - cardLeft}px, ${vy - cardTop}px)`;
      if (reorder) {
        flip(container, () => { for (const c of want) container.appendChild(c); }, 240, card);
        const current = [...container.children].filter(c => c !== card && drag.visible.has(c));
        showZone(current, at);
      }
    }

    function move(event) {
      if (!drag) return;
      const dx = event.clientX - drag.startX;
      const dy = event.clientY - drag.startY;
      if (!drag.active && Math.hypot(dx, dy) < THRESHOLD) return;
      drag.pointer = {clientX: event.clientX, clientY: event.clientY};
      if (drag.frame) return;
      //Pointer events can arrive faster than the browser can lay out a reorder. Coalesce them to
      //one update per frame; up() flushes the last point if a frame is still pending.
      drag.frame = requestAnimationFrame(() => {
        if (!drag) return;
        drag.frame = 0;
        update(drag.pointer);
      });
    }

    function up() {
      if (drag?.frame) {
        cancelAnimationFrame(drag.frame);
        drag.frame = 0;
        update(drag.pointer);
      }
      stop();
      hideZone();
      if (!drag) return;
      const d = drag;
      drag = null;
      d.card.classList.remove("dragging");
      document.body.classList.remove("layout-dragging");
      if (!d.active) { d.card.style.scale = d.inlineScale; return; } //a plain press: nothing moved, nothing to save
      //The card lands: its pointer-follow transform and scale give way to its new layout slot with one glide.
      const glide = window.UI?.fullMotion?.();
      if (glide) {
        d.card.style.transition = "none";
        void d.card.offsetWidth;
        d.card.style.transition = "transform 220ms var(--ease-settle), scale 220ms var(--ease-settle)";
        d.card.style.transform = "";
        d.card.style.scale = d.inlineScale;
        const settle = () => { d.card.style.transition = ""; };
        d.card.addEventListener("transitionend", settle, { once: true });
        setTimeout(settle, 260); //if the transition is interrupted, still give the inline property back
      } else {
        d.card.style.transform = "";
        d.card.style.scale = d.inlineScale;
        d.card.style.transition = "";
      }
      opts.onDrop([...container.children].filter(c => d.visible.has(c)).map(c => c.dataset.card), d.id);
    }

    function cancel() {
      stop();
      hideZone();
      if (!drag) return;
      const d = drag;
      drag = null;
      d.card.classList.remove("dragging");
      d.card.style.scale = d.inlineScale;
      document.body.classList.remove("layout-dragging");
      d.card.style.transform = "";
      if (d.active) flip(container, () => {
        const kids = new Map([...container.children].filter(c => c.dataset.card).map(c => [c.dataset.card, c]));
        for (const id of d.origin) {
          const el = kids.get(id);
          if (el) container.appendChild(el);
        }
      });
      opts.onCancel?.();
    }

    function key(event) {
      if (event.key !== "Escape" || !drag?.active) return;
      event.preventDefault();
      event.stopPropagation();
      cancel();
    }

    container.addEventListener("pointerdown", event => { begin(event); });
    beginFn = begin;
    cancelFn = cancel;

    //begin is public so a view can hand a gesture straight into a drag: Home's long-press starts the
    //jiggle and then lets the same held pointer move the card without the person letting go.
    function begin(event) {
      if (drag || event.button !== 0 || !opts.canDrag()) return false;
      if (event.target.closest?.("button, a, input, select, textarea, summary, label, [role='button']")) return false;
      //The card is the nearest ancestor that is a direct child of the container.
      let card = event.target;
      while (card && card.parentElement !== container) card = card.parentElement;
      if (!card || !card.dataset.card) return false;
      const r = card.getBoundingClientRect();
      drag = {
        card, id: card.dataset.card, active: false, startX: event.clientX, startY: event.clientY,
        frame: 0, pointer: null,
        grabDX: event.clientX - r.left, grabDY: event.clientY - r.top, inlineScale: card.style.scale,
        origin: [...container.children].filter(c => c.dataset.card).map(c => c.dataset.card),
        visible: new Set([...container.children].filter(c => c.dataset.card && c.getClientRects().length)),
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
      window.addEventListener("pointercancel", cancel);
      window.addEventListener("keydown", key, true);
      return true;
    }
  }

  return {attach, flip, begin: (...args) => beginFn?.(...args), cancel: () => cancelFn?.()};
})();
