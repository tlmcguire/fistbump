// Item 111: Reference manager. Pure helper; no model calls.
window.Item111 = (() => {
  const linkReference = (r,a) => r + ":" + a;
  return { linkReference };
})();
