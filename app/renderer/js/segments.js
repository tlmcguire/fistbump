// Segmented controls (Text/PDF, Changes/Edit/PDF, Active/Archived/All, Active/Archived/Trash,
// Instant/AI, and draft version tabs) share one sliding pill thumb that glides to the chosen
// option instead of jumping. It follows aria-selected or aria-pressed, however the view changes them.
// The MutationObserver lives in ui.js alongside the segMarker observer; this module only exposes
// its sync/watch functions so both pill systems share a single document-level observer.
window.Segments = (() => {
  const GROUPS = ".tabs, .tracker-scopes, .draft-mode-toggle, .draft-versions, .segmented";
  const CHOSEN = '[aria-selected="true"], [aria-pressed="true"]';

  const sync = group => {
    const chosen = group.querySelector(CHOSEN);
    if (!chosen || !chosen.offsetWidth) {
      group.classList.remove("has-pill");
      group._pillGeometry = "";
      return;
    }
    const width = chosen.offsetWidth;
    const x = chosen.offsetLeft;
    const geometry = `${x}:${width}`;
    //Do not write inherited custom properties when a counter changed text but the pill did not
    //move. Unchanged values otherwise invalidate the whole group's style on every animation frame.
    if (group._pillGeometry !== geometry) {
      group.style.setProperty("--pill-x", `${x}px`);
      group.style.setProperty("--pill-w", `${width}px`);
      group._pillGeometry = geometry;
    }
    if (!group.classList.contains("has-pill")) {
      //the first placement does not slide in from the left edge
      group.classList.add("pill-still", "has-pill");
      requestAnimationFrame(() => requestAnimationFrame(() => group.classList.remove("pill-still")));
    }
    if (group._observedChosen !== chosen) {
      if (group._observedChosen) sizes?.unobserve(group._observedChosen);
      group._observedChosen = chosen;
      sizes?.observe(chosen);
    }
  };

  const sizes = typeof ResizeObserver === "function" ? new ResizeObserver(entries => {
    for (const entry of entries) {
      const target = entry.target;
      if (!target.isConnected) { sizes.unobserve(target); continue; }
      const group = target.matches?.(GROUPS) ? target : target.closest?.(GROUPS);
      if (group) sync(group);
    }
  }) : null;
  const watch = group => {
    if (group.dataset.pill) { sync(group); return; }
    group.dataset.pill = "1";
    sizes?.observe(group);
    sync(group);
  };

  document.querySelectorAll(GROUPS).forEach(watch);

  return { GROUPS, sync, watch };
})();
