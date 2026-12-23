// Item 134: Pico tone & verbosity setting. Pure helper; no model calls.
window.Item134 = (() => {
  const verbosity = l => l === "quiet" ? 0 : l === "lively" ? 2 : 1;
  return { verbosity };
})();
