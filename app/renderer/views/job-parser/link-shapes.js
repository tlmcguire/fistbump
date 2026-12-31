// Job link shapes (round 5 module diet): the pure link helpers the Find tab needs — which links
// are direct-fetch ATS links, what a pasted link normalizes to, and the site name a listing URL
// belongs to. Extracted from job-parser.js (3,516 lines) as the first per-panel split; the view
// destructures these at the top of mount, so its call sites did not change. Loaded before
// job-parser.js like the other job-parser sibling modules.
window.JobLinkShapes = (() => {
  const normalizeJobLink = value => {
    const t = String(value || "").trim();
    return window.PostingInput.link(t) || (/^https?:\/\//i.test(t) ? t : `https://${t}`);
  };

  // Detects a direct-fetch ATS link (Greenhouse, Lever, Ashby) vs any external job link (LinkedIn, Indeed, etc.).
  const isDirectATSLink = value => {
    const t = String(value || "").trim();
    if (!t || /\s/.test(t)) return false;
    let url;
    try { url = new URL(normalizeJobLink(t)); } catch { return false; }
    if (url.username || url.password) return false;
    const [board, id, action, extra] = url.pathname.replace(/^\/+|\/+$/g, "").split("/");
    if (extra !== undefined) return false;
    if (["boards.greenhouse.io", "job-boards.greenhouse.io"].includes(url.hostname)) {
      return /^[a-z0-9][a-z0-9_-]{0,63}$/i.test(board) && id === "jobs" && /^\d+$/.test(action || "");
    }
    if (!/^[a-z0-9][a-z0-9_.-]{0,63}$/i.test(board) || !/^[a-z0-9-]{6,64}$/i.test(id || "")) return false;
    const host = url.hostname.replace(/\.$/, "");
    if (host === "jobs.ashbyhq.com") return !action || action === "application";
    return ["jobs.lever.co", "jobs.eu.lever.co"].includes(host) && (!action || action === "apply");
  };

  const looksLikeJobLink = value => Boolean(window.PostingInput.link(value));

  const siteNameFromURL = value => {
    const t = String(value || "").trim();
    if (!t) return "";
    try {
      const host = new URL(normalizeJobLink(t)).hostname.replace(/^www\./i, "").toLowerCase();
      if (host === "candidateportal.ceipal.com") return "CEIPAL";
      if (host === "joinhandshake.com" || host.endsWith(".joinhandshake.com")) return "Handshake";
      if (host === "linkedin.com" || host.endsWith(".linkedin.com")) return "LinkedIn";
      if (host === "indeed.com" || host.endsWith(".indeed.com")) return "Indeed";
      if (host === "glassdoor.com" || host.endsWith(".glassdoor.com")) return "Glassdoor";
      if (host.includes("workday")) return "Workday";
      if (host === "wellfound.com" || host === "angel.co") return "Wellfound";
      if (host === "ziprecruiter.com" || host.endsWith(".ziprecruiter.com")) return "ZipRecruiter";
      if (host.includes("smartrecruiters")) return "SmartRecruiters";
      if (host.includes("icims")) return "iCIMS";
      if (host.includes("jobvite")) return "Jobvite";
      return host;
    } catch {
      return "";
    }
  };

  return { isDirectATSLink, looksLikeJobLink, normalizeJobLink, siteNameFromURL };
})();
