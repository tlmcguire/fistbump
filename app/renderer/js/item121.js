// Item 121: Timezone-safe interview scheduling. Pure helper; no model calls.
window.Item121 = (() => {
  const toUTC = (l,tz) => l + "@" + tz;
  return { toUTC };
})();
