// What Find jobs remembers between searches, kept apart from the DOM so it can be tested on its own:
// the results each search got last time (shown at once while a fresh search runs), how a fresh result list
// differs from the one on screen, and which single filter, taken off, would bring back the most postings.
window.SearchState = (() => {
  const CACHE_KEY = "fistbump.search-cache";
  const MAX_ENTRIES = 6;
  const MAX_AGE = 12 * 3600 * 1000; //the boards themselves are read from disk for 6 hours; older answers are not worth showing first
  const MAX_BYTES = 1_200_000;      //what is kept on disk; the rest of the memory cache dies with the window

  const memory = new Map(); //key -> {data, at}, newest last

  const store = () => {
    try { return typeof localStorage === "undefined" ? null : localStorage; } catch { return null; }
  };

  //The same search always gives the same key, whatever order its fields were written in and however its words were
  //capitalized or spaced: "Software Engineer" and " software  engineer" are one search, and share one kept answer.
  const fold = value => typeof value === "string" ? value.trim().replace(/\s+/g, " ").toLowerCase()
    : Array.isArray(value) ? value.map(fold) : value;
  const queryKey = query => JSON.stringify(Object.keys(query || {}).sort().map(key => [key, fold(query[key])]));

  const hydrate = () => {
    if (memory.size) return;
    try {
      const kept = JSON.parse(store()?.getItem(CACHE_KEY) || "[]");
      if (Array.isArray(kept)) for (const entry of kept.reverse()) if (entry?.key && entry.data?.postings) memory.set(entry.key, {data: entry.data, at: entry.at});
    } catch {
      //a damaged copy is as good as none
    }
  };

  const persist = () => {
    const entries = [...memory].reverse().map(([key, {data, at}]) => ({key, at, data}));
    const kept = [];
    let bytes = 0;
    for (const entry of entries) {
      const size = JSON.stringify(entry).length;
      if (bytes + size > MAX_BYTES) break;
      bytes += size;
      kept.push(entry);
    }
    try {
      if (kept.length) store()?.setItem(CACHE_KEY, JSON.stringify(kept));
      else store()?.removeItem(CACHE_KEY);
    } catch {
      //storage is full or off: the memory copy still serves this window
    }
  };

  const get = (query, now = Date.now()) => {
    hydrate();
    const entry = memory.get(queryKey(query));
    if (!entry || now - entry.at > MAX_AGE) return null;
    return entry;
  };

  const put = (query, data, now = Date.now()) => {
    hydrate();
    const key = queryKey(query);
    memory.delete(key); //moves it to the newest place
    memory.set(key, {data, at: now});
    while (memory.size > MAX_ENTRIES) memory.delete(memory.keys().next().value);
    persist();
  };

  const clear = () => {
    memory.clear();
    try { store()?.removeItem(CACHE_KEY); } catch {}
  };

  //"3 minutes ago" for the line that says how old the results on screen are
  const age = (at, now = Date.now()) => {
    const minutes = Math.max(0, Math.round((now - at) / 60000));
    if (minutes < 1) return "just now";
    if (minutes < 60) return `${minutes} ${minutes === 1 ? "minute" : "minutes"} ago`;
    const hours = Math.round(minutes / 60);
    return `${hours} ${hours === 1 ? "hour" : "hours"} ago`;
  };

  //How a fresh list differs from the one on screen. Rows already shown are left alone; only what is new or gone is counted.
  const diff = (shown, fresh, keyOf) => {
    const had = new Set(shown.map(keyOf));
    const has = new Set(fresh.map(keyOf));
    const added = fresh.filter(item => !had.has(keyOf(item)));
    const removed = shown.filter(item => !has.has(keyOf(item)));
    const sameOrder = !added.length && !removed.length && shown.every((item, i) => keyOf(item) === keyOf(fresh[i]));
    return {added, removed, same: sameOrder};
  };

  //Each filter chip knows which search fields it sets; taking it off gives the search without it.
  const RELAX = {
    "search-radius": q => { delete q.radius_miles; },
    "search-location": q => { q.location = ""; },
    "search-source": q => { q.source = ""; delete q.collection_id; delete q.discovery_source; delete q.discovery_feeds; delete q.discovery_depth; delete q.discovery_token; },
    ...Object.fromEntries(["remotive", "arbeitnow", "himalayas", "usajobs", "adzuna", "brave_web"].map(source =>
      [`search-feed-${source}`, q => { q.discovery_feeds = (q.discovery_feeds || []).filter(feed => feed !== source); }])),
    "search-industry": q => { q.categories = []; },
    "search-title-expression": q => { delete q.title_expression; },
    "search-clearance": q => { delete q.clearance; },
    "search-remote-country": q => { delete q.remote_country; },
    "search-sponsorship": q => { delete q.sponsorship; },
    "search-max-required-years": q => { delete q.max_required_years; },
    "search-employment-type": q => { delete q.employment_type; },
    "search-expand-titles": q => { delete q.expand_titles; },
    "search-work-mode": q => { q.work_mode = "Any"; },
    "search-posted": q => { q.posted_within = 0; },
    "search-pay-min": q => { q.pay_min = 0; },
    "search-pay-max": q => { q.pay_max = 0; },
    "search-require-pay": q => { q.require_pay = false; },
    "search-exclude": q => { q.exclude = []; },
    "search-min-fit": q => { q.min_fit = 0; },
    "search-max-missing": q => { q.max_missing = null; },
    "search-min-pay-rating": q => { q.min_pay_rating = ""; },
    "search-min-benefits": q => { q.min_benefits = ""; },
    "search-min-living": q => { q.min_living = ""; },
  };

  const canRelax = ids => ids.length > 0 && ids.every(id => id in RELAX);
  const relax = (query, ids) => {
    const copy = {...query, categories: [...(query.categories || [])], exclude: [...(query.exclude || [])]};
    for (const id of ids) RELAX[id]?.(copy);
    return copy;
  };

  //Asks probe(query) how many postings a search without each filter would match, one at a time, and answers with the
  //filter whose removal gains the most, or null when none gains enough to be worth saying. A filter that never
  //narrowed anything gains nothing, so it is never the one offered. isStale() lets a newer search stop the probing.
  const bestRelaxation = async (query, filters, matched, probe, {minGain = 3, limit = 4, isStale = () => false} = {}) => {
    let best = null;
    for (const filter of filters.filter(f => canRelax(f.ids)).slice(0, limit)) {
      if (isStale()) return null;
      let count;
      try { count = await probe(relax(query, filter.ids)); } catch { continue; }
      if (isStale()) return null;
      const gain = count - matched;
      if (gain >= minGain && (!best || gain > best.gain)) best = {filter, gain, count};
    }
    return best;
  };

  //Listings the person has opened, so a result list can tell them apart from ones not yet looked at. Newest last, capped.
  const SEEN_KEY = "fistbump.seen";
  const SEEN_MAX = 600;
  const seenList = () => {
    try {
      const kept = JSON.parse(store()?.getItem(SEEN_KEY) || "[]");
      return Array.isArray(kept) ? kept : [];
    } catch { return []; }
  };
  const seen = key => Boolean(key) && seenList().includes(key);
  const markSeen = key => {
    if (!key) return;
    const kept = seenList().filter(k => k !== key);
    kept.push(key);
    try { store()?.setItem(SEEN_KEY, JSON.stringify(kept.slice(-SEEN_MAX))); } catch { /* it just will not be remembered */ }
  };

  //Postings grouped by company, in the order each company first appears, so a company with several openings reads
  //as one block. Companies with one posting stay where they were. Returns [{company, items}] with items in order.
  const groupByCompany = postings => {
    const groups = new Map();
    for (const item of postings) {
      const name = String(item.company_name || "").trim() || "Unknown company";
      if (!groups.has(name)) groups.set(name, []);
      groups.get(name).push(item);
    }
    return [...groups].map(([company, items]) => ({company, items}));
  };

  //Prewarm: the search that last worked is read again quietly after the app opens, so that when it is run its answer is
  //already fresh. Nothing is drawn. community listings are not read from the boards, so they are not kept for this.
  const LAST_KEY = "fistbump.last-query";
  const PREWARM_AFTER = 30 * 60 * 1000; //an answer younger than this is already fresh enough
  //The boards are kept on disk for 6 hours after they were read. A kept answer older than this means some of them would
  //have to be asked for again, and a quiet start-up read never costs the boards a request, so it is left alone.
  const PREWARM_UNTIL = 5 * 3600 * 1000;
  const remember = query => {
    if (!query || query.source === "community" || query.include_community) return;
    try { store()?.setItem(LAST_KEY, JSON.stringify(query)); } catch { /* it just will not be prewarmed */ }
  };
  //search(backendQuery) reads the boards; isBusy() says whether a search the person started is under way
  const prewarm = async (search, {isBusy = () => false, now = Date.now()} = {}) => {
    let query;
    try { query = JSON.parse(store()?.getItem(LAST_KEY) || "null"); } catch { query = null; }
    if (!query?.keywords || isBusy()) return false;
    const kept = get(query, now);
    if (!kept || now - kept.at < PREWARM_AFTER || now - kept.at > PREWARM_UNTIL) return false;
    try {
      const {include_community, ...backendQuery} = query;
      const data = await search({...backendQuery, offset: 0});
      if (isBusy() || !data?.postings) return false;
      put(query, data);
      return true;
    } catch {
      return false; //a canceled or failed prewarm costs nothing
    }
  };

  const DISMISSALS_KEY = "fistbump.search-dismissals";
  const dismissalKey = posting => posting.identity || JSON.stringify([posting.source, posting.board, posting.external_id]);
  const dismissalFacts = posting => JSON.stringify([
    posting.position_title, posting.company_name, posting.location, posting.work_mode, posting.pay_min, posting.pay_max,
    posting.clearance, posting.employment_type, posting.close_date,
  ]);
  const dismissed = () => {
    try {
      return new Map(JSON.parse(store()?.getItem(DISMISSALS_KEY) || "[]"));
    } catch {
      return new Map();
    }
  };
  const dismissal = (posting, entries) => {
    const entry = entries.get(dismissalKey(posting));
    return entry?.facts === dismissalFacts(posting) ? entry.reason : "";
  };
  const setDismissal = (posting, reason) => {
    const entries = dismissed();
    const key = dismissalKey(posting);
    entries.delete(key);
    if (reason) entries.set(key, {reason, facts: dismissalFacts(posting)});
    const storage = store();
    if (!storage) throw new Error("Could not save the dismissal.");
    storage.setItem(DISMISSALS_KEY, JSON.stringify([...entries].slice(-1000)));
  };

  return {queryKey, get, put, clear, age, diff, relax, canRelax, bestRelaxation, MAX_AGE, remember, prewarm, seen, markSeen, groupByCompany, dismissed, dismissal, setDismissal};
})();
