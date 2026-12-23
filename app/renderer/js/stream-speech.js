// Reads a streaming draft to a screen reader without reading it token by token (item 80). The model's text arrives
// as a growing preview; a live region that spoke every update would be unusable. This hands out only finished
// sentences, at most once per `wait` ms, each part named once, and `flush` says what is left when the part ends.
// Pure and timer-injected so the unit tests need no browser.
window.StreamSpeech = (() => {
  // The text up to and including the last finished sentence: a . ! ? or … followed by white space, or a line break.
  // "3.5" and "e.g" mid-word do not end one; the unfinished tail waits for more text or for flush.
  const finished = text => {
    for (let i = text.length - 1; i >= 0; i--) {
      const c = text[i];
      if (c === "\n") return text.slice(0, i + 1);
      if (".!?\u2026".includes(c) && i + 1 < text.length && /\s/.test(text[i + 1])) return text.slice(0, i + 1);
    }
    return "";
  };

  const create = ({say, wait = 2500, setTimer = setTimeout, clearTimer = clearTimeout} = {}) => {
    const parts = new Map(); // key -> {label, text, spoken}
    let cooling = false;
    let timer = null;
    let lastKey = null;

    const next = (key, part, force) => {
      const text = force ? part.text.trimEnd() : finished(part.text);
      if (!text.startsWith(part.spoken)) part.spoken = ""; // the model rewrote what it had said: start the part again
      if (text.length <= part.spoken.length) return "";
      const chunk = text.slice(part.spoken.length).trim();
      part.spoken = text;
      if (!chunk) return "";
      const named = lastKey !== key && part.label ? `${part.label}: ${chunk}` : chunk;
      lastKey = key;
      return named;
    };
    const release = force => {
      const out = [];
      for (const [key, part] of parts) { const chunk = next(key, part, force); if (chunk) out.push(chunk); }
      if (out.length) say(out.join(" "));
      return out.length > 0;
    };
    const cool = () => {
      cooling = true;
      timer = setTimer(() => { cooling = false; timer = null; if (release(false)) cool(); }, wait);
    };

    return {
      // The part `key` now reads `text` in full. The first finished sentence goes out at once; later ones wait their turn.
      push(key, label, text) {
        const part = parts.get(key) || {label, text: "", spoken: ""};
        part.text = String(text || "");
        parts.set(key, part);
        if (!cooling && release(false)) cool();
      },
      // The round finished or failed: say any unfinished tail, stop the timer.
      flush() { clearTimer(timer); timer = null; cooling = false; release(true); },
      reset() { clearTimer(timer); timer = null; cooling = false; parts.clear(); lastKey = null; },
    };
  };

  return {create, finished};
})();
