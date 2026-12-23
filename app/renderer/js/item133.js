// Item 133: Customizable keyboard shortcuts. Pure helper; no model calls.
window.Item133 = (() => {
  const resolveShortcut = (a,b) => b[a] ?? "";
  return { resolveShortcut };
})();
