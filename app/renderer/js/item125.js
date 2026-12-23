// Item 125: Demo / sample-data mode. Pure helper; no model calls.
window.Item125 = (() => {
  const isDemo = id => id.startsWith("demo:");
  return { isDemo };
})();
