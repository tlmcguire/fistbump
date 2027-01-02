// adjacent-demand nudges. One line, evidence inline, default-off.
window.Adjacent = (() => {
  const enabled = () => localStorage.getItem("adjacent.enabled") === "1";
  async function load() {
    if (!enabled()) return [];
    const res = await window.FistBumpAPI.adjacent.list();
    return res?.nudges || [];
  }
  function render(host, nudges) {
    if (!nudges.length) { host.hidden = true; return; }
    const n = nudges[0];
    host.innerHTML = "";
    const p = document.createElement("p");
    p.className = "adjacent-nudge";
    p.textContent = n.line;
    const why = document.createElement("button");
    why.type = "button";
    why.textContent = "Why am I seeing this?";
    why.title = n.source + ", " + n.vintage;
    why.onclick = () => window.UI?.alert?.(`Based on ${n.source} (${n.vintage}).`);
    const notNow = document.createElement("button");
    notNow.type = "button";
    notNow.textContent = "Not now";
    notNow.onclick = async () => { await window.FistBumpAPI.adjacent.mute({soc: n.soc, kind: "not_now"}); host.hidden = true; };
    host.append(p, why, notNow);
    host.hidden = false;
  }
  return {enabled, load, render};
})();
