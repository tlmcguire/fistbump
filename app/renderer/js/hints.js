// Small, honest hints about a posting, worked out from what the search already returned (no extra requests).
window.Hints = (() => {
  const DAY = 86400000;
  const OLD_AFTER = 60; //days since a board last touched a posting before it may well be a stale "ghost"

  //Words for a posting that has sat untouched for a long time, or "" when it is recent or the date is unknown.
  const stale = (posting, now = Date.now()) => {
    const then = Date.parse(posting?.updated_at || "");
    if (Number.isNaN(then) || then <= 0) return "";
    const days = Math.floor((now - then) / DAY);
    return days >= OLD_AFTER ? `Last updated ${days >= 365 ? "over a year" : `${Math.round(days / 30)} months`} ago` : "";
  };

  //Postings that are the same job listed twice (same company, title and place, ignoring case and spacing). The first
  //of each is kept; `Duplicates` counts what was folded in, adding to whatever the backend already folded.
  const dedupe = postings => {
    const norm = s => String(s || "").toLowerCase().replace(/\s+/g, " ").trim();
    const seen = new Map();
    const out = [];
    for (const p of postings || []) {
      const key = [p.company_name, p.position_title, p.location].map(norm).join("|");
      const first = seen.get(key);
      if (first) first.duplicates = (first.duplicates || 0) + 1;
      else { const copy = {...p}; seen.set(key, copy); out.push(copy); }
    }
    return out;
  };

  //Applications gone quiet with no next step planned: a nudge to follow up. Each stage has its own delay (item 51).
  //Applied counts from the day it went out and defaults to a week; Screening and Interviewing count from the last
  //change and are off (0) until set. Oldest first. Rejected, archived and already-scheduled ones are left alone.
  const FOLLOW_UP_AFTER = 7;
  const cadence = settings => ({
    Applied: Number(settings?.["followup.applied_days"]) || FOLLOW_UP_AFTER,
    Screening: Number(settings?.["followup.screening_days"]) || 0,
    Interviewing: Number(settings?.["followup.interviewing_days"]) || 0,
  });
  const followUps = (apps, now = Date.now(), after = FOLLOW_UP_AFTER) => {
    const delays = typeof after === "object" ? after : {Applied: after};
    const since = a => a.status === "Applied" ? a.date_applied : a.updated_at;
    return (apps || [])
      .filter(a => delays[a.status] > 0 && !a.archived_at && !a.next_step_date && since(a))
      .map(a => ({app: a, days: Math.floor((now - Date.parse(`${String(since(a)).slice(0, 10)}T12:00:00`)) / DAY)}))
      .filter(x => x.days >= delays[x.app.status])
      .sort((x, y) => y.days - x.days);
  };

  //Searches the resume suggests: the first target position, then the skills used in the most roles. A suggestion only; it is
  //run when picked, so it costs no requests.
  const searchIdeas = master => {
    const out = [];
    const target = master?.profile?.target_positions?.find(t => String(t).trim());
    if (target) out.push({query: String(target).trim(), detail: "Your target position"});
    const counts = new Map();
    for (const list of [master?.profile?.skills || [], ...(master?.experiences || []).map(e => e.skills || [])]) {
      for (const raw of new Set(list.map(x => String(x).trim()).filter(Boolean))) {
        const key = raw.toLowerCase();
        counts.set(key, {name: raw, n: (counts.get(key)?.n || 0) + 1});
      }
    }
    const top = [...counts.values()].sort((a, b) => b.n - a.n).slice(0, 2).map(x => x.name);
    if (top.length) out.push({query: top.join(" "), detail: "Skills your resume shows most"});
    return out;
  };

  //What changed in a listing since it was saved: title, place, work mode and pay, read from the posting a search already
  //returned (the saved job's text is not compared, and nothing is requested). [] when nothing differs or a field is unknown.
  const norm = s => String(s || "").toLowerCase().replace(/\s+/g, " ").trim();
  const money = n => n >= 1000 ? `$${Math.round(n / 1000)}k` : `$${n}`;
  const changes = (job, posting) => {
    const out = [];
    if (!job || !posting) return out;
    if (posting.position_title && job.position_title && norm(posting.position_title) !== norm(job.position_title)) out.push(`Title is now “${posting.position_title}”`);
    if (posting.location && job.location && norm(posting.location) !== norm(job.location)) out.push(`Location is now ${posting.location}`);
    if (posting.work_mode && job.work_mode && norm(posting.work_mode) !== norm(job.work_mode)) out.push(`Work mode is now ${posting.work_mode}`);
    if (posting.pay_min && job.pay_min && (posting.pay_min !== job.pay_min || (posting.pay_max || 0) !== (job.pay_max || 0))) {
      out.push(`Pay is now ${money(posting.pay_min)}${posting.pay_max ? `–${money(posting.pay_max)}` : ""}, was ${money(job.pay_min)}${job.pay_max ? `–${money(job.pay_max)}` : ""}`);
    }
    return out;
  };

  //Fit over time. Each time a job's fit is worked out it is kept (only when it differs from the last one), up to 12 a job,
  //so the Job page can say how it moved as the resume changed. Kept on this computer only.
  const FIT_KEY = "fistbump.fit-history";
  const readFits = storage => { try { const v = JSON.parse(storage.getItem(FIT_KEY) || "{}"); return v && typeof v === "object" ? v : {}; } catch { return {}; } };
  const recordFit = (storage, jobId, percent, now = Date.now()) => {
    if (!Number.isFinite(percent)) return [];
    const all = readFits(storage);
    const list = Array.isArray(all[jobId]) ? all[jobId] : [];
    if (!list.length || list[list.length - 1].p !== percent) {
      list.push({t: now, p: percent});
      all[jobId] = list.slice(-12);
      try { storage.setItem(FIT_KEY, JSON.stringify(all)); } catch { /* it just will not be kept */ }
    }
    return all[jobId] || list;
  };
  //"up from 58% (Nov 3)", "down from 70% (Nov 3)", or "" with fewer than two readings or no movement
  const fitTrend = (history, locale) => {
    if (!Array.isArray(history) || history.length < 2) return "";
    const first = history[0], last = history[history.length - 1];
    if (first.p === last.p) return "";
    const when = new Date(first.t).toLocaleDateString(locale, {month: "short", day: "numeric"});
    return `${last.p > first.p ? "up" : "down"} from ${first.p}% (${when})`;
  };

  //Item 68: posting lifecycle signals the backend worked out from what searches returned. One {kind, text, detail} per
  //signal, in the backend's order; [] when the posting has none. Dates are shown as the day only.
  const day = stamp => String(stamp || "").slice(0, 10);
  const lifecycle = life => (life?.signals || []).map(kind => {
    if (kind === "reposted") return {kind, text: "Reposted", detail: `Came back after it was gone, or under a new ID (${day(life.reposted_at)}).`};
    if (kind === "long_live") return {kind, text: `Live ${life.live_days} days`, detail: `First seen ${day(life.first_seen_at)}. A posting open this long may be a ghost job.`};
    if (kind === "requirements_changed") return {kind, text: "Requirements changed", detail: `Its requirements changed on ${day(life.requirements_changed_at)}. Check what is new before applying.`};
    if (kind === "vanished") return {kind, text: "No longer listed", detail: `A complete check stopped finding it on ${day(life.vanished_at)}. It may be filled.`};
    return null;
  }).filter(Boolean);

  // ---------- agenda effort (item 58) ----------
  //How long each kind of agenda item usually takes, by its type alone (no model, no guessing from the text):
  //a follow-up is a short note, a due next step is a quick action plus the note, reviewing suggestions is a
  //sitting, and tailoring a whole resume is the long one.
  const EFFORT_MINUTES = {follow: 5, due: 10, review: 15, tailor: 45};
  const effort = kind => {
    const minutes = EFFORT_MINUTES[kind] ?? 15;
    return {minutes, band: minutes <= 10 ? "quick" : minutes <= 20 ? "short" : "deep"};
  };
  //"5 min", "45 min", "1 h", "1 h 5 min": each phrase is its own translatable pattern
  const effortLabel = minutes => {
    const h = Math.floor(minutes / 60), m = minutes % 60;
    return !h ? `${m} min` : m ? `${h} h ${m} min` : `${h} h`;
  };
  //The same items, shortest first. The sort is stable, so equal efforts keep their priority order.
  const byEffort = items => items.map((item, i) => [item, i])
    .sort((a, b) => effort(a[0].kind).minutes - effort(b[0].kind).minutes || a[1] - b[1]).map(([item]) => item);
  const totalEffort = items => items.reduce((sum, item) => sum + effort(item.kind).minutes, 0);

  return {effort, effortLabel, byEffort, totalEffort, EFFORT_MINUTES, stale, dedupe, lifecycle, followUps, cadence, searchIdeas, changes, recordFit, fitTrend, OLD_AFTER, FOLLOW_UP_AFTER};
})();
