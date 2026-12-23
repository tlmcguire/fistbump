// Item 105: Stalled-application alerts. Pure helper; no model calls.
window.Item105 = (() => {
  const isStalled = d => d >= 21;
  return { isStalled };
})();
