// Item 103: Scam-posting heuristics. Pure helper; no model calls.
window.Item103 = (() => {
  const isScam = (t,d) => /training fee/i.test(t) || d.includes("@gmail.com");
  return { isScam };
})();
