// Sound cues, off by default. Short tones made in code with the Web Audio API (no audio files). Two opt-ins:
// "Sound cues" plays for milestones (a first save, suggestions ready, an application sent, an offer), and
// "Sounds for small actions" adds a quieter tick for accept, reject, save and copy. Nothing plays unless the person
// turned the matching switch on in Settings, never under Motion: None, and never while the window is in the background.
// A plugin can add cues with Sound.register(name, notes, {fine}).
window.Sound = (() => {
  //each cue is a few notes: [frequency Hz, start s, length s]
  const CUES = {
    done: [[523.25, 0, 0.14], [783.99, 0.1, 0.22]],                       //a small rising pair
    sent: [[440, 0, 0.1], [659.25, 0.08, 0.2]],
    offer: [[523.25, 0, 0.14], [659.25, 0.1, 0.14], [783.99, 0.2, 0.34]], //a three-note lift
    ready: [[587.33, 0, 0.12], [880, 0.09, 0.2]],                         //suggestions are ready to review
    tick: [[880, 0, 0.06]],                                               //a small action went through
    saved: [[659.25, 0, 0.07], [783.99, 0.06, 0.1]],
    rejected: [[392, 0, 0.09]],                                           //lower and shorter than an accept
    alert: [[659.25, 0, 0.12], [523.25, 0.1, 0.2]],                       //a notification's own sound (item 81), chosen per kind
    toggle: [[740, 0, 0.05]],                                             //a switch was flipped
    undo: [[587.33, 0, 0.06], [440, 0.05, 0.08]],                         //a small step back down
    palette: [[987.77, 0, 0.05]],                                         //the command palette opened
  };
  //cues that need the second switch, "Sounds for small actions"
  const FINE = new Set(["tick", "saved", "rejected", "toggle", "undo", "palette"]);
  const LEVEL = {fine: 0.035, normal: 0.06};
  let ctx = null;
  const enabled = () => window.Prefs?.get?.("soundCues") === true && !document.documentElement.classList.contains("reduce-motion");
  //whether one named cue would play now
  const allowed = name => enabled() && !document.hidden && (!FINE.has(name) || window.Prefs?.get?.("soundCuesFine") === true);
  const register = (name, notes, {fine = false} = {}) => {
    if (!/^[a-z][a-z0-9-]*$/.test(String(name)) || !Array.isArray(notes) || !notes.length || notes.length > 8) throw new TypeError("a cue needs a name and up to 8 notes");
    if (!notes.every(n => Array.isArray(n) && n.length === 3 && n.every(Number.isFinite) && n[0] >= 80 && n[0] <= 4000 && n[2] > 0 && n[2] <= 1)) throw new TypeError("a note is [Hz, start, length]");
    CUES[name] = notes;
    fine ? FINE.add(name) : FINE.delete(name);
  };

  //A notification's sound is its own opt-in (Settings > Notifications), so it plays with the window in the
  //background too; it still stays quiet under Motion: None.
  const cue = (name, {background = false} = {}) => {
    const notes = CUES[name];
    if (!notes) return false;
    if (background ? document.documentElement.classList.contains("reduce-motion") : !allowed(name)) return false;
    const level = FINE.has(name) ? LEVEL.fine : LEVEL.normal;
    try {
      ctx = ctx || new (window.AudioContext || window.webkitAudioContext)();
      if (ctx.state === "suspended") ctx.resume();
      const t0 = ctx.currentTime + 0.01;
      for (const [freq, start, length] of notes) {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = "sine";
        osc.frequency.value = freq;
        gain.gain.setValueAtTime(0.0001, t0 + start);
        gain.gain.exponentialRampToValueAtTime(level, t0 + start + 0.02); //quiet: a cue, not an alert
        gain.gain.exponentialRampToValueAtTime(0.0001, t0 + start + length);
        osc.connect(gain).connect(ctx.destination);
        osc.start(t0 + start);
        osc.stop(t0 + start + length + 0.02);
      }
      return true;
    } catch { return false; }
  };
  //Every switch the person flips. The two sound switches play their own samples in Settings.
  document.addEventListener?.("change", event => {
    const el = event.target;
    if (event.isTrusted && el?.getAttribute?.("role") === "switch" && !String(el.id).startsWith("pref-sound-cues")) cue("toggle");
  });
  return {cue, enabled, allowed, register, CUES};
})();
