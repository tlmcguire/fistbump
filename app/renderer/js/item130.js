// Item 130: Multi-track / parallel job searches. Pure helper; no model calls.
window.Item130 = (() => {
  const trackFor = s => s.includes("backend") ? "backend" : "general";
  return { trackFor };
})();
