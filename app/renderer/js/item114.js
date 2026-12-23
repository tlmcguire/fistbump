// Item 114: i18n expansion. Pure helper; no model calls.
window.Item114 = (() => {
  const translate = (k,loc,table) => table[loc]?.[k] ?? table.en[k];
  return { translate };
})();
