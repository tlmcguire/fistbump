// Resume fit, explained. The backend says which required skills the resume shows, which it probably covers, and
// which it lacks. This turns that into the score the person sees, the one strongest piece of evidence and the one
// biggest gap, the resume bullet behind each match, and the person's own corrections: "I have this" for a skill the
// app missed, "Not a requirement" for a line it misread. Corrections stay on this computer, per listing.
window.Fit = (() => {
  const KEY = "fistbump.fit-overrides";
  const norm = skill => String(skill ?? "").trim().toLowerCase();

  const store = () => {
    try { return typeof localStorage === "undefined" ? null : localStorage; } catch { return null; }
  };
  const readAll = () => {
    try {
      const all = JSON.parse(store()?.getItem(KEY) || "{}");
      return all && typeof all === "object" && !Array.isArray(all) ? all : {};
    } catch {
      return {};
    }
  };

  //One listing, the same listing whether it was found in search, opened from a link, or saved
  const keyFor = job => job?.board && job?.external_id ? `${job.board}/${job.external_id}` : job?.id ? `job/${job.id}` : "";

  const get = key => key ? {...(readAll()[key] || {})} : {};
  //kind is "have" (the resume does show it), "ignore" (not a real requirement), "ignore-have" (the same, for a skill
  //the resume was already matched on), or null to take a correction back
  const KINDS = new Set(["have", "ignore", "ignore-have"]);
  const isIgnore = kind => kind === "ignore" || kind === "ignore-have";
  const set = (key, skill, kind) => {
    if (!key) return;
    const all = readAll();
    const mine = {...(all[key] || {})};
    if (KINDS.has(kind)) mine[norm(skill)] = kind;
    else delete mine[norm(skill)];
    if (Object.keys(mine).length) all[key] = mine;
    else delete all[key];
    try { store()?.setItem(KEY, JSON.stringify(all)); } catch {}
  };
  const reset = key => {
    const all = readAll();
    delete all[key];
    try { store()?.setItem(KEY, JSON.stringify(all)); } catch {}
  };

  //One group of skills (matched, likely, missing) with the person's corrections applied.
  const adjustGroup = (group = {}, overrides = {}) => {
    const out = {have: [], likely: [], missing: [], ignored: [], claimed: []};
    const verdict = skill => overrides[norm(skill)];
    for (const m of group.matched || []) {
      if (isIgnore(verdict(m.skill))) out.ignored.push({skill: m.skill, was: "have"});
      else out.have.push(m);
    }
    for (const l of group.likely || []) {
      if (isIgnore(verdict(l.skill))) out.ignored.push({skill: l.skill, was: "likely"});
      else if (verdict(l.skill) === "have") { out.have.push({skill: l.skill, experience_ids: [], claimed: true}); out.claimed.push(l.skill); }
      else out.likely.push(l);
    }
    for (const skill of group.missing || []) {
      if (isIgnore(verdict(skill))) out.ignored.push({skill, was: "gap"});
      else if (verdict(skill) === "have") { out.have.push({skill, experience_ids: [], claimed: true}); out.claimed.push(skill); }
      else out.missing.push(skill);
    }
    return out;
  };

  //The score the backend computes (a likely skill earns half), over the skills left after the corrections.
  const adjust = (analysis, overrides = {}) => {
    const req = adjustGroup(analysis?.required?.tech, overrides);
    const pref = adjustGroup(analysis?.preferred?.tech, overrides);
    const total = req.have.length + req.likely.length + req.missing.length;
    const score = total ? (req.have.length + 0.5 * req.likely.length) / total : 1;
    //the strongest evidence: the skill shown in the most places on the resume, never one the person only claimed
    const shown = req.have.filter(m => !m.claimed);
    const strongest = shown.reduce((best, m) => !best || (m.experience_ids || []).length > (best.experience_ids || []).length ? m : best, null);
    return {
      required: req, preferred: pref, total, score, percent: Math.round(score * 100),
      strongest,
      gap: req.missing[0] || null, //the backend lists them in the order the posting asks for them
      corrected: req.claimed.length + req.ignored.length + pref.claimed.length + pref.ignored.length,
    };
  };

  //Lines of an experience's description and impact, with their bullet marks taken off
  const lines = experience => ["description", "impact"].flatMap(field =>
    String(experience?.[field] || "").split(/\r\n?|\n/).map(text => ({field, text: text.replace(/^\s*(?:[-*•·▪]\s+)?/, "").trim()})).filter(l => l.text));

  const matcher = skill => {
    const word = norm(skill).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    return new RegExp(`(^|[^a-z0-9+#])(${word})(?![a-z0-9+#]|-[a-z])`, "i");
  };

  //text cut around the first place it names the skill: [before, the skill as written, after], or null
  const split = (text, skill) => {
    const m = matcher(skill).exec(text || "");
    if (!m) return null;
    const at = m.index + m[1].length;
    return [text.slice(0, at), m[2], text.slice(at + m[2].length)];
  };

  //A search result's own fit numbers, with the corrections that can be read from them. With none, they are the backend's own.
  const adjustFit = (fit, overrides = {}) => {
    if (!fit || !Object.keys(overrides).length) return fit;
    const missing = [], likely = [];
    let have = fit.matched, total = fit.required, changed = false;
    for (const skill of fit.missing || []) {
      const v = overrides[norm(skill)];
      if (v === "have") { have++; changed = true; } else if (isIgnore(v)) { total--; changed = true; } else missing.push(skill);
    }
    for (const skill of fit.likely || []) {
      const v = overrides[norm(skill)];
      if (v === "have") { have++; changed = true; } else if (isIgnore(v)) { total--; changed = true; } else likely.push(skill);
    }
    if (!changed) return fit;
    const percent = total > 0 ? Math.round(((have + 0.5 * likely.length) / total) * 100) : 100;
    return {...fit, percent, matched: have, required: Math.max(total, 0), missing, likely, corrected: true};
  };

  //The resume bullets that show a skill, the experiences the backend named first. [] when the skill sits only in a skills list.
  const bulletsFor = (skill, evidenceIds, experiences, limit = 2) => {
    if (!skill) return [];
    const test = matcher(skill);
    const byId = new Map((experiences || []).map(e => [e.id, e]));
    const order = [...new Set([...(evidenceIds || []), ...(experiences || []).map(e => e.id)])];
    const out = [];
    for (const id of order) {
      const experience = byId.get(id);
      if (!experience) continue;
      for (const line of lines(experience)) {
        if (!test.test(line.text)) continue;
        out.push({experience_id: id, field: line.field, text: line.text,
          where: [experience.job_title, experience.company_name].filter(Boolean).join(", ")});
        if (out.length >= limit) return out;
        break; //one bullet per experience is enough to point at
      }
    }
    return out;
  };

  //The backend's analysis, rewritten with the corrections applied, for the views that show the whole skill breakdown.
  const applyTo = (analysis, overrides = {}) => {
    if (!analysis || !Object.keys(overrides).length) return analysis;
    const fix = group => { const g = adjustGroup(group, overrides); return {...group, matched: g.have, likely: g.likely, missing: g.missing}; };
    const half = split => ({...split, tech: fix(split?.tech)});
    return {...analysis, required: half(analysis.required), preferred: half(analysis.preferred), score: adjust(analysis, overrides).score};
  };

  //How a skill is written on screen. The backend gives lowercase names; these are the ones whose proper form is not just a capital.
  const PROPER = {
    sql: "SQL", nosql: "NoSQL", aws: "AWS", gcp: "GCP", api: "API", apis: "APIs", rest: "REST", graphql: "GraphQL", json: "JSON", html: "HTML",
    css: "CSS", php: "PHP", ai: "AI", ml: "ML", etl: "ETL", crm: "CRM", erp: "ERP", sap: "SAP", seo: "SEO", ui: "UI", ux: "UX", qa: "QA",
    sre: "SRE", sdk: "SDK", ios: "iOS", macos: "macOS", ci: "CI", cd: "CD", "ci/cd": "CI/CD", jwt: "JWT", oauth: "OAuth", saas: "SaaS",
    javascript: "JavaScript", typescript: "TypeScript", "node.js": "Node.js", nodejs: "Node.js", "react.js": "React", devops: "DevOps",
    github: "GitHub", gitlab: "GitLab", postgresql: "PostgreSQL", mysql: "MySQL", mongodb: "MongoDB", tensorflow: "TensorFlow",
    pytorch: "PyTorch", kubernetes: "Kubernetes", "c++": "C++", "c#": "C#", ".net": ".NET", excel: "Excel", tableau: "Tableau", "power bi": "Power BI",
  };
  const display = skill => {
    const text = String(skill ?? "").trim();
    const proper = PROPER[text.toLowerCase()];
    if (proper) return proper;
    if (text !== text.toLowerCase()) return text; //already written with its own capitals
    return text.replace(/(^|[^a-z0-9])([a-z])/, (_, lead, letter) => lead + letter.toUpperCase());
  };

  return {keyFor, display, get, reset, set, adjust, applyTo, adjustGroup, adjustFit, bulletsFor, split, isIgnore, norm};
})();
