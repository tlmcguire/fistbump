// Item 109: Quiet-company watchdog. Pure helper; no model calls.
window.Item109 = (() => {
  const isQuiet = d => d >= 30;
  return { isQuiet };
})();
