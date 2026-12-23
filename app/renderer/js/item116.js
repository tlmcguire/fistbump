// Item 116: Commute / hybrid-fit filter. Pure helper; no model calls.
window.Item116 = (() => {
  const commuteFit = (m,h) => m <= 60 && h <= 3;
  return { commuteFit };
})();
