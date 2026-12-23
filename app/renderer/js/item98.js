// Item 98: Keyboard-depth audit. Pure helper; no model calls.
window.Item98 = (() => {
  const escapeLayer = s => s.length ? s[s.length-1] : "";
  return { escapeLayer };
})();
