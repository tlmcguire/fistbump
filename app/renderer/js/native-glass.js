// Native Liquid Glass for the macOS window chrome.
//
// The Rust bridge (src-tauri/src/liquid_glass.rs) inserts public-API NSGlassEffectView views
// (macOS 26+, NSVisualEffectView fallback earlier) behind the webview at the rectangles reported
// here. When it confirms they are live, the root gets .native-glass and CSS drops the chrome's own
// paint so the system material shows through. Everywhere else — Windows, Linux, older systems,
// reduced transparency, high contrast, or the setting turned off — the solid web surfaces stay.
// App content is never touched: glass is only for chrome strips over empty window background, or
// the full window in the Pure Glass theme.
window.NativeGlass = (() => {
  const root = document.documentElement;
  const reduceQuery = typeof matchMedia === "function"
    ? matchMedia("(prefers-reduced-transparency: reduce)")
    : null;
  let frame = 0;
  let lastKey = "";
  let lastClassKey = "";
  let lastTintKey = "";
  let cachedTint = null;
  let busy = false;
  let pending = false;
  let probe = null;
  let sampler = null;

  // Resolves any CSS colour (oklab(), color-mix(), rgb()...) to "#rrggbb" by painting one pixel.
  const toHex = (css) => {
    if (!css) return null;
    if (!sampler) {
      const c = document.createElement("canvas");
      c.width = c.height = 1;
      sampler = c.getContext("2d", {willReadFrequently: true});
    }
    if (!sampler) return null;
    sampler.clearRect(0, 0, 1, 1);
    sampler.fillStyle = "#000000";
    sampler.fillStyle = css;
    sampler.fillRect(0, 0, 1, 1);
    const [r, g, b] = sampler.getImageData(0, 0, 1, 1).data;
    const h = n => n.toString(16).padStart(2, "0");
    return `#${h(r)}${h(g)}${h(b)}`;
  };

  const tokenHex = (token) => {
    if (!probe) {
      probe = document.createElement("span");
      probe.style.cssText = "position:absolute;left:-9999px;top:-9999px;width:0;height:0;pointer-events:none";
    }
    if (!probe.isConnected && document.body) document.body.append(probe);
    probe.style.background = `var(${token})`;
    return toHex(getComputedStyle(probe).backgroundColor);
  };

  const themeKey = () => `${root.dataset.theme || "classic"}|${root.classList.contains("day") ? "d" : ""}${root.classList.contains("darker") ? "k" : ""}${root.classList.contains("high-contrast") ? "h" : ""}`;

  // Cached per theme/mode so window resizes never trigger a synchronous canvas GPU readback.
  const tint = () => {
    const tk = themeKey();
    if (tk === lastTintKey) return cachedTint;
    lastTintKey = tk;
    const cs = getComputedStyle(root);
    const alpha = parseFloat(cs.getPropertyValue("--glass-alpha"));
    if (!(alpha > 0)) { cachedTint = null; return null; }
    const hex = tokenHex("--glass-tint");
    if (!hex) { cachedTint = null; return null; }
    const a = Math.round(Math.max(0, Math.min(1, alpha)) * 255).toString(16).padStart(2, "0");
    cachedTint = `${hex}${a}`;
    return cachedTint;
  };

  const wanted = () => Boolean(window.api?.glass)
    && root.classList.contains("platform-darwin")
    && window.Prefs?.get?.("glass") !== false
    && !root.classList.contains("no-glass")
    && !root.classList.contains("high-contrast")
    && !reduceQuery?.matches;

  const collect = () => {
    if (!wanted()) return null;
    // Normal themes keep the solid, cohesive navigation bar (an edge-to-edge glass strip bolted
    // onto an opaque canvas reads as a mismatched slab). Only the opt-in Pure Glass theme uses a
    // single full-window NSGlassEffectView behind the clear page.
    if (root.dataset.theme !== "glass") return null;
    const app = document.querySelector(".app");
    const r = app?.getBoundingClientRect();
    if (!r || r.width < 1 || r.height < 1) return null;
    return [{id: "canvas", x: 0, y: 0, width: Math.round(r.width), height: Math.round(r.height), cornerRadius: 0, tint: tint(), style: "regular", anchor: "fill"}];
  };

  const send = async (config) => {
    try {
      return await window.api.glass.set(config);
    } catch {
      return null;
    }
  };

  const apply = async () => {
    if (!window.api?.glass?.set) return;
    if (busy) { pending = true; return; }
    busy = true;
    try {
      const regions = collect();
      const dark = !root.classList.contains("day");
      if (!regions || !regions.length) {
        const offKey = `off|${dark ? 1 : 0}`;
        if (lastKey !== offKey) {
          lastKey = offKey;
          // The window appearance still follows the app's day/night mode even when glass is off.
          await send({enabled: false, dark, regions: []});
        }
        root.classList.remove("native-glass");
        return;
      }
      const zoom = parseFloat(getComputedStyle(root).zoom) || 1;
      const config = {enabled: true, zoom, dark, regions};
      // Viewport size in the key: a vertical-only resize leaves the strip's rect identical, yet the
      // native view's bottom-anchored frame still needs the new window height.
      const key = `${JSON.stringify(config)}|${innerWidth}x${innerHeight}`;
      if (key === lastKey) return;
      lastKey = key;
      const status = await send(config);
      root.classList.toggle("native-glass", Boolean(status?.active));
      if (!status?.active) lastKey = "";
    } finally {
      busy = false;
      if (pending) {
        pending = false;
        schedule();
      }
    }
  };

  const schedule = () => {
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      apply();
    });
  };

  // Only react to root class changes that actually affect glass geometry, appearance, or state.
  const significantClassKey = () =>
    ["bar-top", "day", "darker", "no-glass", "high-contrast", "platform-darwin"]
      .map(c => (root.classList.contains(c) ? 1 : 0))
      .join("") + `|${root.dataset.theme || ""}`;

  const start = () => {
    if (window.api?.platform !== "darwin" || !window.api?.glass) return;
    lastClassKey = significantClassKey();
    window.addEventListener("resize", schedule, {passive: true});
    const app = document.querySelector(".app");
    if (app && typeof ResizeObserver === "function") new ResizeObserver(schedule).observe(app);
    if (typeof MutationObserver === "function") {
      new MutationObserver(() => {
        const next = significantClassKey();
        if (next === lastClassKey) return;
        lastClassKey = next;
        lastTintKey = "";
        schedule();
      }).observe(root, {attributes: true, attributeFilter: ["class", "data-theme"]});
    }
    reduceQuery?.addEventListener?.("change", schedule);
    window.Prefs?.onChange?.(key => {
      if (key === "glass" || key === "barPosition" || key === "mode" || key === "theme" || key === "dayTheme" || key === "nightTheme" || key === "textSize" || key === "highContrast") {
        lastTintKey = "";
        schedule();
      }
    });
    window.addEventListener("fistbump:backend-ready", schedule);
    apply();
  };

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();

  return {refresh: schedule};
})();
