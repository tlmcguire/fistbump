// Item 104: More like this. Pure helper; no model calls.
window.Item104 = (() => {
  const similarity = (a,b) => a === b ? 1 : 0.5;
  return { similarity };
})();
