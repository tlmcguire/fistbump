// Item 117: Per-task model routing. Pure helper; no model calls.
window.Item117 = (() => {
  const modelFor = t => t === "triage" ? "fast" : "careful";
  return { modelFor };
})();
