// App lock: optional password protection. The backend answers 423 while the lock is closed, so this
// file only draws the lock screen, the Settings controls and the idle timer. The password never leaves the
// device and the backend keeps only a salted hash. This keeps other people out of the window; it does not
// encrypt the database file on disk.
window.AppLock = (() => {
  const api = () => window.FistBumpAPI;
  let screen = null;
  let state = {enabled: false, locked: false};
  let idleTimer = 0;
  let idleMinutes = 0;

  const el = (tag, props = {}, ...kids) => {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(props)) {
      if (k === "text") node.textContent = v;
      else if (k.startsWith("on")) node.addEventListener(k.slice(2), v);
      else if (v === true) node.setAttribute(k, "");
      else if (v !== false && v != null) node.setAttribute(k, v);
    }
    node.append(...kids.flat().filter(Boolean));
    return node;
  };

  //The lock screen covers the window and makes everything behind it inert, so keys and screen readers skip it.
  const show = () => {
    if (screen) return;
    const app = document.querySelector("main, #app") || document.body.firstElementChild;
    const input = el("input", {type: "password", id: "lock-password", autocomplete: "current-password", "aria-label": "Password", required: true});
    const say = el("p", {class: "lock-say", role: "alert"});
    const go = el("button", {type: "submit", class: "primary", text: "Unlock"});
    const form = el("form", {class: "lock-card"},
      el("h1", {text: "FistBump is locked"}),
      el("p", {class: "lock-hint", text: "Enter your password to open your jobs, resumes and notes."}),
      input, say, go);
    form.addEventListener("submit", async event => {
      event.preventDefault();
      go.disabled = true;
      say.textContent = "";
      try {
        await api().lock.unlock(input.value);
        location.reload(); //views loaded while locked are empty; start them again with the data
      } catch (error) {
        say.textContent = error.message || "Could not unlock.";
        input.select();
        go.disabled = false;
      }
    });
    screen = el("div", {id: "lock-screen", role: "dialog", "aria-modal": "true", "aria-label": "FistBump is locked"}, form);
    document.body.append(screen);
    for (const child of document.body.children) if (child !== screen && child.tagName !== "SCRIPT") child.inert = true;
    input.focus();
  };

  const lockNow = async () => {
    try { await api().lock.lock(); } catch {}
    location.reload(); //the reload shows the lock screen and drops every view's data
  };

  //Idle timer: any input restarts it; at the limit the app locks.
  const arm = () => {
    clearTimeout(idleTimer);
    if (!state.enabled || state.locked || !idleMinutes) return;
    idleTimer = setTimeout(lockNow, idleMinutes * 60_000);
  };
  for (const type of ["pointerdown", "keydown", "wheel"]) document.addEventListener(type, arm, {capture: true, passive: true});

  const readAutoLock = async () => {
    try { idleMinutes = Number((await api().settings.get())["lock.auto_minutes"]) || 0; } catch { idleMinutes = 0; }
    arm();
  };

  // ---- Settings ----
  const mountSettings = host => {
    const status = el("p", {class: "setting-status", role: "status"});
    const say = (text, bad = false) => { status.textContent = text; status.classList.toggle("is-error", bad); };
    const field = (label, id, auto) => {
      const input = el("input", {type: "password", id, autocomplete: auto, minlength: "6", maxlength: "200"});
      return {input, row: el("label", {class: "lock-field"}, el("span", {text: label}), input)};
    };
    const draw = () => {
      if (!state.enabled) {
        const pw = field("New password", "lock-new", "new-password");
        const again = field("Repeat password", "lock-again", "new-password");
        const set = el("button", {type: "button", class: "primary", text: "Turn on app lock", onclick: async () => {
          if (pw.input.value !== again.input.value) return say("The two passwords do not match.", true);
          try {
            state = await api().lock.enable(pw.input.value);
            say("App lock is on. It locks every time FistBump opens. There is no way to recover a forgotten password.");
            draw();
          } catch (error) { say(error.message, true); }
        }});
        host.replaceChildren(
          el("div", {class: "setting"}, el("div", {class: "setting-text"},
            el("span", {class: "setting-label", text: "Password protection"}),
            el("p", {text: "Ask for a password when FistBump opens. It keeps other people at your computer out of the app; it does not encrypt your data file. Choose one you will remember: it cannot be recovered."}))),
          el("div", {class: "lock-fields"}, pw.row, again.row, set), status);
        return;
      }
      const cur = field("Current password", "lock-current", "current-password");
      const next = field("New password", "lock-change-new", "new-password");
      const auto = el("select", {id: "lock-auto", "aria-label": "Lock after inactivity"},
        [[0, "Never"], [1, "1 minute"], [5, "5 minutes"], [15, "15 minutes"], [30, "30 minutes"], [60, "1 hour"]]
          .map(([v, t]) => el("option", {value: String(v), text: t})));
      auto.value = [...auto.options].some(o => Number(o.value) === idleMinutes) ? String(idleMinutes) : "0";
      auto.addEventListener("change", async () => {
        try { await api().settings.put({"lock.auto_minutes": Number(auto.value)}); idleMinutes = Number(auto.value); arm(); say("Saved."); }
        catch (error) { say(error.message, true); }
      });
      const change = el("button", {type: "button", text: "Change password", onclick: async () => {
        try { await api().lock.change(cur.input.value, next.input.value); cur.input.value = next.input.value = ""; say("Password changed."); }
        catch (error) { say(error.message, true); }
      }});
      //Turning the lock off has its own field, so it is clear the password is asked for again.
      const off = field("Enter your password again", "lock-off", "current-password");
      const remove = el("button", {type: "button", class: "quiet", text: "Turn off app lock", onclick: async () => {
        if (!off.input.value) return say("Enter your password again to turn off the app lock.", true);
        try { state = await api().lock.disable(off.input.value); say("App lock is off."); draw(); }
        catch (error) { say(error.message, true); }
      }});
      host.replaceChildren(
        el("div", {class: "setting"}, el("div", {class: "setting-text"},
          el("span", {class: "setting-label", text: "App lock is on"}),
          el("p", {text: "FistBump asks for the password every time it opens."})),
          el("button", {type: "button", id: "lock-now", text: "Lock now", onclick: lockNow})),
        el("div", {class: "setting"}, el("div", {class: "setting-text"},
          el("span", {class: "setting-label", text: "Lock after inactivity"})), auto),
        el("div", {class: "lock-fields"}, cur.row, next.row, el("div", {class: "lock-actions"}, change)),
        el("div", {class: "setting"}, el("div", {class: "setting-text"},
          el("span", {class: "setting-label", text: "Turn off app lock"}),
          el("p", {text: "Unlocking FistBump is not enough to turn the lock off. You have to enter your password a second time here."}))),
        el("div", {class: "lock-fields"}, off.row, el("div", {class: "lock-actions"}, remove)), status);
    };
    draw();
  };

  let started = false, starting = false;
  const start = async () => {
    if (started || starting) return;
    starting = true;
    //the bridge installs window.api; the e2e harness installs it a moment after the page scripts run
    for (let i = 0; i < 100 && !(window.api?.lock && window.FistBumpAPI?.lock); i++) await new Promise(r => setTimeout(r, 50));
    started = true;
    await load();
  };
  const load = async () => {
    const host = document.getElementById("app-lock-settings");
    try { state = await api().lock.status(); } catch { if (host) mountError(host); return; }
    if (state.locked) { show(); return; }
    await readAutoLock();
    if (host) mountSettings(host);
  };
  //A card that cannot reach the backend says so instead of staying empty.
  const mountError = host => host.replaceChildren(
    el("div", {class: "setting"}, el("div", {class: "setting-text"},
      el("p", {class: "setting-status is-error", role: "alert", text: "Could not load the app lock settings."})),
      el("button", {type: "button", text: "Try again", onclick: load})));
  //window.api is installed by the bridge script, which loads before this one runs.
  window.addEventListener("DOMContentLoaded", () => start());
  if (document.readyState !== "loading") start();

  return {show, lockNow};
})();
