// Item 131: Advanced search operators. Pure helper; no model calls.
window.Item131 = (() => {
  const parseQuery = q => ({raw: q, has_and: q.includes(" AND "), has_site: q.includes("site:")});
  return { parseQuery };
})();
