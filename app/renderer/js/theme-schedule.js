// Theme schedule (item 71): which part of the day it is, for the day theme and the night theme, and when that
// changes next. Pure time arithmetic on local wall-clock times ("HH:MM"), so it is tested without a page.
// Loaded before prefs.js, which uses it to pick the theme at first paint and to switch at the boundary.
(root => {
  const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/;
  const DAY_MINUTES = 24 * 60;

  //"07:30" -> 450; anything that is not a 24-hour time -> null
  const minutesOf = time => {
    const m = TIME.exec(String(time ?? ""));
    return m ? Number(m[1]) * 60 + Number(m[2]) : null;
  };
  const valid = time => minutesOf(time) !== null;

  //Day runs from dayStart up to (not including) nightStart, and may cross midnight either way:
  //07:00-19:00 is an ordinary day; 22:00-06:00 is a day that wraps (someone who works nights).
  //Equal or unreadable times mean there is no night: always day, so nothing flips back and forth.
  const isDay = (now, dayStart, nightStart) => {
    const d = minutesOf(dayStart);
    const n = minutesOf(nightStart);
    if (d === null || n === null || d === n) return true;
    const m = now.getHours() * 60 + now.getMinutes();
    return d < n ? m >= d && m < n : m >= d || m < n;
  };

  //The next moment, strictly after now, at which the period changes; null when it never does.
  //Built from local dates, so a daylight-saving jump moves the boundary with the clock on the wall.
  const nextBoundary = (now, dayStart, nightStart) => {
    const d = minutesOf(dayStart);
    const n = minutesOf(nightStart);
    if (d === null || n === null || d === n) return null;
    let best = null;
    for (const mins of [d, n]) {
      for (const offset of [0, 1]) {
        const at = new Date(now.getFullYear(), now.getMonth(), now.getDate() + offset, Math.floor(mins / 60), mins % 60, 0, 0);
        if (at.getTime() > now.getTime() && (best === null || at.getTime() < best.getTime())) best = at;
      }
    }
    return best;
  };

  //"day" or "night" for a schedule. source: "times" uses dayStart/nightStart; "system" uses the
  //computer's light (day) or dark (night) appearance.
  const period = (now, {source, dayStart, nightStart, systemLight} = {}) => {
    if (source === "system") return systemLight ? "day" : "night";
    return isDay(now, dayStart, nightStart) ? "day" : "night";
  };

  //How long to wait before looking again: until just after the next boundary, but never more than
  //maxWait, so a computer that slept through a boundary or had its clock changed still catches up.
  const delayUntilNext = (now, dayStart, nightStart, maxWait = 15 * 60 * 1000) => {
    const next = nextBoundary(now, dayStart, nightStart);
    if (!next) return maxWait;
    return Math.max(250, Math.min(maxWait, next.getTime() - now.getTime() + 250));
  };

  const api = {TIME, DAY_MINUTES, minutesOf, valid, isDay, nextBoundary, period, delayUntilNext};
  root.ThemeSchedule = api;
  if (typeof module !== "undefined" && module.exports) module.exports = api;
})(typeof window !== "undefined" ? window : globalThis);
