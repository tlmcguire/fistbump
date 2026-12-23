// Item 100: Sound-cue expansion. Pure helper; no model calls.
window.Item100 = (() => {
  const cueVolume = a => ["toggle","undo","palette"].includes(a) ? 0.2 : 0;
  return { cueVolume };
})();
