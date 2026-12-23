// Item 113: Bullet quantifier. Pure helper; no model calls.
window.Item113 = (() => {
  const needsQuantify = b => !/\d/.test(b);
  return { needsQuantify };
})();
