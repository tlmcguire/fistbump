// Quiet hours and the digest (item 57): pure rules, no DOM, so they can be tested alone.
// A notification is "urgent" when its kind is on the always-urgent list; urgent ones ignore quiet hours.
// Everything else that would fire inside the window is queued, and sent as one digest when the window ends.
window.Quiet = (() => {
  const KINDS = {
    interview: "Interviews today or tomorrow",
    due: "Follow-ups and next steps that are due",
    matches: "New roles from scheduled searches",
    download: "Model downloads finishing",
    approvals: "Agent proposals to review",
  };

  const minutes = text => {
    const m = /^(\d{1,2}):(\d{2})$/.exec(String(text || "").trim());
    if (!m) return null;
    const h = Number(m[1]), min = Number(m[2]);
    return h < 24 && min < 60 ? h * 60 + min : null;
  };

  //Whether `date` falls inside start..end, a window that may cross midnight (22:00 to 07:00). Equal times, or a
  //time that is not HH:MM, mean no window. The start is inside and the end is outside.
  const inQuietHours = (date, start, end) => {
    const a = minutes(start), b = minutes(end);
    if (a === null || b === null || a === b) return false;
    const now = date.getHours() * 60 + date.getMinutes();
    return a < b ? now >= a && now < b : now >= a || now < b;
  };

  const urgentKinds = text => String(text || "").split(",").map(s => s.trim()).filter(Boolean);

  //What to do with a notification: send it now, or queue it for the digest.
  const route = ({kind, now = new Date(), enabled, start, end, urgent}) =>
    !enabled || urgentKinds(urgent).includes(kind) || !inQuietHours(now, start, end) ? "send" : "queue";

  //One notification for a whole queue: a count and the first few titles, never N pings.
  const digest = queue => {
    const items = (queue || []).filter(q => q && q.title);
    if (!items.length) return null;
    const lines = [...new Set(items.map(q => q.body ? `${q.title}: ${q.body}` : q.title))];
    const shown = lines.slice(0, 3).join("; ");
    const more = lines.length > 3 ? ` and ${lines.length - 3} more` : "";
    return {
      title: items.length === 1 ? "1 update while you were away" : `${items.length} updates while you were away`,
      body: `${shown}${more}. Open Fistbump to review.`,
    };
  };

  return {KINDS, inQuietHours, route, digest, urgentKinds, minutes};
})();
