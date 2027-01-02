// Achievements: the durable side of Pico's milestones. The backend works out what has been earned from the
// data Fistbump already keeps (GET /v1/achievements), so this file only draws it: a gallery in Settings, and
// one gentle toast the first time something new is earned. The toast and the gallery read the same list, so they
// cannot disagree. The only thing stored here is a marker of which toasts already showed (settings key
// achievements.seen); the first check marks whatever is already earned without a toast, so old data never
// fires a burst on first run.
window.Achievements = (() => {
  const SEEN = "achievements.seen";
  const INIT = "_init";
  const mascot = file => `views/graphics/mascots/${file}`;

  const list = () => window.FistBumpAPI.achievements.list();

  const day = stamp => {
    const when = new Date(stamp);
    if (Number.isNaN(when.getTime())) return "";
    return new Intl.DateTimeFormat(window.I18n?.locale?.() === "en" ? undefined : window.I18n?.locale?.(), {dateStyle: "medium"}).format(when);
  };

  //"7 of 10 applications": the unit says what is counted
  const progressText = p => {
    if (!p) return "";
    const unit = p.unit === "applications_week" ? "applications in one week" : "applications";
    return `${p.current} of ${p.target} ${unit}`;
  };

  let checking = false;
  let timer = null;
  //Looks for something newly earned. The first ever check only records what is already there. At most one toast,
  //and none while another is showing; the next check tries again, so nothing is lost and nothing stacks.
  const check = async () => {
    if (checking) return false;
    checking = true;
    try {
      const [items, settings] = await Promise.all([list(), window.FistBumpAPI.settings.get()]);
      const seen = Array.isArray(settings?.[SEEN]) ? settings[SEEN] : [];
      const earned = items.filter(item => item.earned_at);
      if (!seen.includes(INIT)) {
        await window.FistBumpAPI.settings.put({[SEEN]: [INIT, ...earned.map(item => item.id)]});
        return false;
      }
      const fresh = earned.filter(item => !seen.includes(item.id));
      if (!fresh.length || document.querySelector(".milestone")) return false;
      const [first] = fresh; //more than one at once is still one toast; the rest are in the gallery
      const shown = window.UI.milestone(`achievement-${first.id}`, {
        pose: first.art,
        title: first.title,
        text: first.description,
        action: "See achievements",
        onAction: () => window.App?.openSettings?.("achievements"),
      });
      //UI.milestone returns false when Pico Chat is quiet or another toast is up; leave those
      //earned achievements unseen so they can still be announced later.
      if (shown === false) return false;
      await window.FistBumpAPI.settings.put({[SEEN]: [...seen, ...fresh.map(item => item.id)]});
      return true;
    } catch {
      return false; //a toast is a nicety; a failed check is simply tried again after the next change
    } finally {
      checking = false;
    }
  };

  //After a change that could earn something (a search saved, a resume tailored, an application moved), look once,
  //a moment later, so a burst of changes is one look.
  const soon = (ms = 1200) => {
    clearTimeout(timer);
    timer = setTimeout(check, ms);
  };

  //the gallery in Settings
  const draw = (root, items) => {
    const {el, fill} = window.DomHelpers;
    const earned = items.filter(item => item.earned_at).length;
    const badge = item => {
      const got = Boolean(item.earned_at);
      const progress = got ? "" : progressText(item.progress);
      return el("li", {class: `ach ${got ? "earned" : "locked"}`},
        el("img", {class: "ach-art", src: mascot(item.art), alt: "", loading: "lazy"}),
        el("div", {class: "ach-text"},
          el("h3", {class: "ach-title", text: item.title}),
          el("p", {class: "ach-state"}, got ? `Earned ${day(item.earned_at)}` : "Not yet earned"),
          el("p", {class: "ach-how", text: item.description}),
          progress ? el("p", {class: "ach-progress", text: progress}) : null));
    };
    fill(root,
      el("p", {class: "ach-intro", text: "Small marks of progress, worked out from what is already on this computer. Nothing here is shared, ranked or timed, and a locked one is just not here yet."}),
      el("p", {class: "ach-count", role: "status", text: `${earned} of ${items.length} earned`}),
      el("ul", {class: "ach-grid", "aria-label": "Achievements"}, items.map(badge)));
  };

  const mount = async () => {
    const root = document.getElementById("achievements-card");
    if (!root) return;
    try {
      draw(root, await list());
    } catch (error) {
      window.DomHelpers.fill(root, window.DomHelpers.el("p", {class: "setting-status", role: "status", text: error?.message || "Could not load achievements."}));
    }
  };

  //quietly note what was already earned, once, shortly after the app opens
  window.addEventListener("load", () => setTimeout(check, 2500));

  return {check, soon, mount, progressText};
})();
