// Item 106: Personal skill-gap trend. Pure helper; no model calls.
window.Item106 = (() => {
  const topGap = c => Object.entries(c).sort((a,b)=>b[1]-a[1])[0]?.[0] ?? "";
  return { topGap };
})();
