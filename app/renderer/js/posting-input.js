// Separate job links from copied descriptions before they enter a single-line field.
window.PostingInput = (() => {
  const knownHost = /^(?:www\.)?(?:(?:[a-z0-9-]+\.)?(?:linkedin\.com|indeed\.com|glassdoor\.com)|wellfound\.com|ziprecruiter\.com|candidateportal\.ceipal\.com|(?:job-)?boards(?:\.eu)?\.greenhouse\.io|grnh\.se|jobs(?:\.eu)?\.lever\.co|jobs\.ashbyhq\.com)\//i;

  const link = value => {
    const text = String(value || "").trim();
    const token = text.match(/^<([^<>]+)>$/)?.[1] || text.match(/^\[[^\]\r\n]+\]\(([^\s]+)\)$/)?.[1] || text;
    if (!token || /[\s<>]/u.test(token) || !(/^https?:\/\//i.test(token) || knownHost.test(token))) return "";
    try {
      const url = new URL(/^https?:\/\//i.test(token) ? token : `https://${token}`);
      if (!url.hostname.includes(".") || url.username || url.password) return "";
      const host = url.hostname.toLowerCase();
      if ((host === "linkedin.com" || host.endsWith(".linkedin.com")) && url.pathname.startsWith("/jobs/")) {
        const id = url.pathname.match(/^\/jobs\/view\/(\d+)\/?$/)?.[1] || url.searchParams.get("currentJobId");
        if (/^\d+$/.test(id || "")) return `https://www.linkedin.com/jobs/view/${id}/`;
      }
      if (host === "candidateportal.ceipal.com" && url.hash.toLowerCase().startsWith("#.job_boards.")) url.hash = "";
      return url.href;
    } catch {
      return "";
    }
  };

  const split = value => {
    const text = String(value || "").trim();
    const url = link(text);
    if (url) return {url, text: ""};
    const lines = text.split(/\r?\n/);
    for (const index of new Set([0, lines.length - 1])) {
      const candidate = lines[index].replace(/^\s*(?:listing|posting|job)(?:\s+(?:link|url))?\s*:\s*/i, "");
      const boundary = link(candidate);
      if (boundary) {
        lines.splice(index, 1);
        return {url: boundary, text: lines.join("\n").trim()};
      }
    }
    // Some paste sources flatten the URL and first line of the posting into one line.
    const leading = text.match(/^([^\s]+)[ \t]+([\s\S]+)$/);
    const firstLink = leading && link(leading[1]);
    return firstLink ? {url: firstLink, text: leading[2].trim()} : {url: "", text};
  };

  const looksLikePosting = value => {
    const parsed = split(value);
    return Boolean(parsed.text && (parsed.url || /[\r\n]/.test(parsed.text) || parsed.text.length > 200));
  };

  return {link, split, looksLikePosting};
})();
