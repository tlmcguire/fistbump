// Item 99: Motion coverage verification. Pure helper; no model calls.
window.Item99 = (() => {
  const shouldCountTo = s => !!s && s !== "hidden";
  return { shouldCountTo };
})();
