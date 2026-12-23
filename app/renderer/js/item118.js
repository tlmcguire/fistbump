// Item 118: Role-family grouping. Pure helper; no model calls.
window.Item118 = (() => {
  const familyFor = t => /engineer/i.test(t) ? "engineer" : /analyst/i.test(t) ? "analyst" : /manager/i.test(t) ? "manager" : "other";
  return { familyFor };
})();
