// The command palette: the omnibox (Cmd/Ctrl+K) also runs commands. Typing "settings", "tracker" or "library" offers
// the place or action by name. Matching is by word start, so "tai" finds "Tailored resumes".
window.Commands = (() => {
  const ALL = [
    {id: "home", label: "Go to Home", words: "home today start", icon: "home", go: a => a.go("home")},
    {id: "jobs", label: "Your jobs", words: "jobs list saved", icon: "list", go: a => { location.hash = "#/list"; }},
    {id: "library", label: "Tailored resumes", words: "library tailored resumes pdf preview", icon: "file", go: a => { location.hash = "#/library"; }},
    {id: "resume", label: "Master resume", words: "master resume cv", icon: "pencil", go: a => a.go("resume")},
    {id: "tracker", label: "Tracker", words: "tracker applications pipeline status", icon: "list", go: a => a.go("tracker")},
    {id: "calendar", label: "Calendar", words: "calendar interviews follow-ups week", icon: "clock", go: a => a.go("calendar")},
    {id: "find", label: "Find jobs", words: "find search browse boards", icon: "search", go: a => a.openTab("tab-find")},
    {id: "paste", label: "Paste a job posting", words: "paste posting add import", icon: "paste", go: a => a.openTab("tab-paste")},
    {id: "settings", label: "Settings", words: "settings preferences keys sources watchlist theme motion", icon: "settings", go: a => a.openTab("tab-settings")},
  ];
  const starts = (text, q) => text.toLowerCase().split(/[^a-z0-9]+/).some(w => w.startsWith(q));
  //Commands whose label or keywords start with every word typed. Nothing typed, nothing offered.
  const match = (query, limit = 4) => {
    const words = String(query || "").toLowerCase().split(/\s+/).filter(Boolean);
    if (!words.length) return [];
    return ALL.filter(c => words.every(w => starts(`${c.label} ${c.words}`, w))).slice(0, limit);
  };
  return {match, ALL};
})();
