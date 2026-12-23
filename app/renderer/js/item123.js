// Item 123: Estimated pay band for silent postings. Pure helper; no model calls.
window.Item123 = (() => {
  const estimateBand = m => [Math.floor(m*0.8), Math.floor(m*1.2)];
  return { estimateBand };
})();
