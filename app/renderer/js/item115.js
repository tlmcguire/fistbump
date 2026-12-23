// Item 115: Mascot states. Pure helper; no model calls.
window.Item115 = (() => {
  const poseFor = e => e === "interview" ? "countdown" : e === "digest" ? "digest" : "idle";
  return { poseFor };
})();
