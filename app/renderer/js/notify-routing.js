// Notification routing (item 81): each kind of notification has its own delivery: right away, held for a
// daily digest, or not at all, and optionally a soft sound. The defaults are what Fistbump did before routing
// existed (every kind immediate, no sound), so nothing changes until the person edits a row in Settings.
// The caller still checks the kind's own switch first; routing only decides how an allowed notification travels.
// The rules live in the `notifications.routing` setting (one validated JSON text, "" = defaults); a held digest
// lives in local storage on this computer, so it survives a restart and is sent at the first window after one.
// A new kind is one line in KINDS.
window.NotifyRouting = (() => {
  const KINDS = [
    {id: "follow-up-due", label: "Follow-ups due", pref: "notifyDue"},
    {id: "interview", label: "Interviews today or tomorrow", pref: "notifyDue"},
    {id: "stalled", label: "Stalled applications", pref: "notifyStalled"},
    {id: "new-matches", label: "New roles from scheduled searches", pref: "notifyNewMatches"},
    {id: "model-download", label: "Model downloads finished", pref: "notifyDownloadFinished"},
    {id: "agent-approvals", label: "Agent approvals waiting", pref: "notifyAgentApprovals"},
  ];
  const MODES = ["immediate", "digest", "off"];
  const DEFAULT_RULE = Object.freeze({mode: "immediate", sound: false});
  const DEFAULT_DIGEST_AT = "09:00";
  const HELD_KEY = "fistbump.notify-digest";
  const MAX_HELD = 200;
  const TIME = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;
  const SLUG = /^[a-z][a-z0-9-]{0,39}$/;

  //The stored text as rules; anything unreadable falls back to the defaults, never to silence.
  function parseRules(text) {
    const rules = {digestAt: DEFAULT_DIGEST_AT, kinds: {}};
    let doc;
    try { doc = text ? JSON.parse(text) : null; } catch { return rules; }
    if (!doc || typeof doc !== "object") return rules;
    if (typeof doc.digest_at === "string" && TIME.test(doc.digest_at)) rules.digestAt = doc.digest_at;
    for (const [kind, rule] of Object.entries(doc.kinds && typeof doc.kinds === "object" ? doc.kinds : {})) {
      if (!SLUG.test(kind) || !rule || !MODES.includes(rule.mode)) continue;
      rules.kinds[kind] = {mode: rule.mode, sound: rule.sound === true};
    }
    return rules;
  }

  //Only what differs from the defaults is stored; all defaults is "".
  function serializeRules(rules) {
    const kinds = {};
    for (const [kind, rule] of Object.entries(rules.kinds || {})) {
      if (rule.mode !== DEFAULT_RULE.mode || rule.sound !== DEFAULT_RULE.sound) kinds[kind] = {mode: rule.mode, sound: rule.sound === true};
    }
    const digestAt = rules.digestAt && rules.digestAt !== DEFAULT_DIGEST_AT ? rules.digestAt : "";
    if (!Object.keys(kinds).length && !digestAt) return "";
    return JSON.stringify({...(digestAt ? {digest_at: digestAt} : {}), kinds});
  }

  const ruleFor = (rules, kind) => rules?.kinds?.[kind] || DEFAULT_RULE;

  //The first digest window strictly after a moment: the next HH:MM on the local clock.
  function nextWindow(atMs, hhmm) {
    const [h, m] = (TIME.test(hhmm) ? hhmm : DEFAULT_DIGEST_AT).split(":").map(Number);
    const d = new Date(atMs);
    d.setHours(h, m, 0, 0);
    if (d.getTime() <= atMs) d.setDate(d.getDate() + 1);
    return d.getTime();
  }

  //deliver(title, body, kinds) sends one OS notification; sound(kind) plays the cue; both are injected so tests fake them.
  function create({now = () => Date.now(), deliver, sound = () => {}, storage, getRules}) {
    const read = () => {
      try {
        const v = JSON.parse(storage.getItem(HELD_KEY) || "[]");
        return Array.isArray(v) ? v.filter(i => i && typeof i.kind === "string" && typeof i.at === "number") : [];
      } catch { return []; }
    };
    const write = items => { try { storage.setItem(HELD_KEY, JSON.stringify(items.slice(-MAX_HELD))); } catch {} };
    const label = kind => KINDS.find(k => k.id === kind)?.label || kind;
    const say = async (title, body, kinds) => {
      await Promise.resolve(deliver(title, body, kinds)).catch(() => {});
      if (kinds.some(k => ruleFor(getRules(), k).sound)) sound();
    };

    //Routes one notification: "sent" now, "held" for the digest, or "dropped" (the kind is off).
    async function send(kind, title, body) {
      const rule = ruleFor(getRules(), kind);
      if (rule.mode === "off") return "dropped";
      if (rule.mode === "digest") {
        write([...read(), {kind, title, body: body || "", at: now()}]);
        return "held";
      }
      await say(title, body, [kind]);
      return "sent";
    }

    //Sends everything whose window has come as one notification (or as itself, when it is alone).
    async function flush() {
      const rules = getRules();
      const t = now();
      const items = read();
      const due = items.filter(i => nextWindow(i.at, rules.digestAt) <= t);
      if (!due.length) return 0;
      write(items.filter(i => !due.includes(i)));
      const live = due.filter(i => ruleFor(rules, i.kind).mode !== "off"); //turned off while held: dropped silently
      if (!live.length) return 0;
      if (live.length === 1) {
        await say(live[0].title, live[0].body, [live[0].kind]);
      } else {
        const counts = new Map();
        for (const i of live) counts.set(i.kind, (counts.get(i.kind) || 0) + 1);
        const body = [...counts].map(([kind, n]) => `${label(kind)}: ${n}`).join("; ");
        await say(`${live.length} updates from Fistbump`, body, [...counts.keys()]);
      }
      return live.length;
    }

    return {send, flush, held: read};
  }

  return {KINDS, MODES, DEFAULT_RULE, DEFAULT_DIGEST_AT, HELD_KEY, MAX_HELD, parseRules, serializeRules, ruleFor, nextWindow, create};
})();
