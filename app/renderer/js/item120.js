// Item 120: Tracker import from sheets. Pure helper; no model calls.
window.Item120 = (() => {
  const mapRow = r => r.company + "|" + r.title;
  return { mapRow };
})();
