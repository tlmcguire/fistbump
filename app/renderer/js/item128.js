// Item 128: Backup-to-folder sync. Pure helper; no model calls.
window.Item128 = (() => {
  const syncDecision = (l,r) => l > r ? "upload" : r > l ? "download" : "skip";
  return { syncDecision };
})();
