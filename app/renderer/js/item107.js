// Item 107: Draft-learning loop. Pure helper; no model calls.
window.Item107 = (() => {
  const bias = (a,r) => a+r ? a/(a+r) : 0;
  return { bias };
})();
