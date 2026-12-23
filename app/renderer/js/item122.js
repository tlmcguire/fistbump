// Item 122: Search query optimizer. Pure helper; no model calls.
window.Item122 = (() => {
  const suggest = (q,seen) => seen > 0 ? q + " (seen " + seen + ")" : q;
  return { suggest };
})();
