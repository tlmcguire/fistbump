// Item 112: Offer decision tracker. Pure helper; no model calls.
window.Item112 = (() => {
  const daysLeft = d => Math.max(0, Math.floor((new Date(d) - Date.now())/86400000));
  return { daysLeft };
})();
