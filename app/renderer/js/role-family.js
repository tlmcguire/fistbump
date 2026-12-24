// Role families (item 118): the same title buckets, in the same order, as rolePatterns in
// backend/internal/api/applications_timeline.go, so the tracker and the analytics agree.
window.RoleFamily = (() => {
  const PATTERNS = [
    ["Manager", /\b(manager|director)\b|\bhead of\b/i],
    ["Engineer", /\b(engineer|engineering|developer|programmer|devops|sre|architect)\b|\bdev\b/i],
    ["Designer", /\b(designer|design|ux|ui)\b/i],
    ["Analyst", /\b(analyst|analytics)\b/i],
  ];
  const ORDER = ["Engineer", "Designer", "Analyst", "Manager", "Other"];
  const of = title => PATTERNS.find(([, re]) => re.test(String(title || "")))?.[0] || "Other";
  //[[family, items]] in a fixed order; empty families are left out and the order inside each is kept
  const group = list => ORDER.map(f => [f, list.filter(a => of(a.position_title) === f)]).filter(([, items]) => items.length);
  return {of, group};
})();
