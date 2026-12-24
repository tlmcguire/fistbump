// Deadlines and last-touched reminders for Home's "What needs you" (item 127).
window.AppDeadlines = (() => {
  const DAY = 86400000;
  const SOON = 7, QUIET = 14;
  const open = a => !a.archived_at && a.status !== "Rejected" && a.status !== "Offered";
  const daysUntil = (date, today) => Math.round((Date.parse(date) - Date.parse(today)) / DAY);
  //[{app, detail}], deadlines first (soonest first), then interviews nothing has happened on
  const items = (apps, today, now = Date.now()) => {
    const due = (apps || []).filter(a => open(a) && a.deadline && a.status === "Saved" && daysUntil(a.deadline, today) <= SOON)
      .sort((x, y) => x.deadline < y.deadline ? -1 : 1)
      .map(a => {
        const n = daysUntil(a.deadline, today);
        return {app: a, detail: n < 0 ? "The application deadline has passed" : n === 0 ? "The application deadline is today"
          : `Application deadline on ${a.deadline}`};
      });
    const quiet = (apps || []).filter(a => open(a) && a.status === "Interviewing" && !(a.next_step_date >= today)
      && now - Date.parse(a.updated_at) > QUIET * DAY)
      .map(a => ({app: a, detail: "Nothing recorded for two weeks. Check in?"}));
    return [...due, ...quiet];
  };
  return {items};
})();
