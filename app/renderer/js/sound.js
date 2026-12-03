// Sound cues, off by default. Short tones made in code with the Web Audio API (no audio files), played only for
// milestones: a first save, a tailored resume built, an application sent, an offer. Nothing plays unless the person
// turned "Sound cues" on in Settings, and never under Motion: None.
window.Sound = (() => {
  //each cue is a few notes: [frequency Hz, start s, length s]
  const CUES = {
    done: [[523.25, 0, 0.14], [783.99, 0.1, 0.22]],                       //a small rising pair
    sent: [[440, 0, 0.1], [659.25, 0.08, 0.2]],
    offer: [[523.25, 0, 0.14], [659.25, 0.1, 0.14], [783.99, 0.2, 0.34]], //a three-note lift
  };
  let ctx = null;
  const enabled = () => window.Prefs?.get?.("soundCues") === true && !document.documentElement.classList.contains("reduce-motion");

  const cue = name => {
    const notes = CUES[name];
    if (!notes || !enabled()) return false;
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
        gain.gain.exponentialRampToValueAtTime(0.06, t0 + start + 0.02); //quiet: a cue, not an alert
        gain.gain.exponentialRampToValueAtTime(0.0001, t0 + start + length);
        osc.connect(gain).connect(ctx.destination);
        osc.start(t0 + start);
        osc.stop(t0 + start + length + 0.02);
      }
      return true;
    } catch { return false; }
  };
  return {cue, enabled, CUES};
})();
