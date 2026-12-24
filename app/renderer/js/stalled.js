// Stalled applications (item 105): Applied or Interviewing, unchanged for a number of days, with no step planned.
// Pure functions; desktop.js sends the notification.
window.Stalled = (() => {
  const DAY = 86400000;
  const DEFAULT_DAYS = 21;
  const threshold = value => {
    const n = Math.floor(Number(value));
    return n >= 1 && n <= 365 ? n : DEFAULT_DAYS;
  };
  //stored times are UTC, as "2026-01-05 10:00:00" or RFC 3339
  const parse = text => {
    const iso = String(text || "").replace(" ", "T");
    return Date.parse(/(Z|[+-]\d\d:?\d\d)$/.test(iso) ? iso : `${iso}Z`);
  };
  const find = (apps, now = Date.now(), days = DEFAULT_DAYS) => {
    const today = new Date(now).toLocaleDateString("en-CA"); //YYYY-MM-DD on this computer's clock
    return (apps || []).filter(a => (a.status === "Applied" || a.status === "Interviewing") && !a.archived_at &&
      !(a.next_step_date && a.next_step_date >= today) && now - parse(a.updated_at) >= threshold(days) * DAY);
  };
  //what has not been said yet: each application once, until it changes and stalls again
  const unsaid = (stalled, said) => stalled.filter(a => said[a.id] !== a.updated_at);
  const message = (list, days) => {
    const names = list.slice(0, 3).map(a => [a.position_title, a.company_name].filter(Boolean).join(" at ") || "A job");
    if (list.length > 3) names.push(`${list.length - 3} more`);
    return {
      title: `${list.length === 1 ? "1 application" : `${list.length} applications`} stuck ${threshold(days)}+ days`,
      body: names.join(", "),
    };
  };
  return {find, unsaid, message, threshold, DEFAULT_DAYS};
})();
