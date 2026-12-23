// Item 124: Company culture red-flag chips. Pure helper; no model calls.
window.Item124 = (() => {
  const cultureFlags = t => ["fast-paced","wear many hats","up to $"].filter(p => t.toLowerCase().includes(p));
  return { cultureFlags };
})();
