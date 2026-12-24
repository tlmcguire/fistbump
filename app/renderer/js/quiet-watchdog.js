// Item 109: the quiet-company watchdog, shared by Settings.
window.QuietWatchdog = {
  flagged: (entries) => (Array.isArray(entries) ? entries.filter((e) => e.quiet) : []),
  describe: (entry) =>
    `${entry.board}${entry.quiet_days ? ` (${entry.quiet_days} days)` : " (no posting seen)"}`,
};
