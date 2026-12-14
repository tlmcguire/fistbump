// The tailor review keyboard loop (item 28). Pure decisions only: given a
// keydown and the review's state, decide what to do. diff-view wires the
// answers to focus, card clicks and the help popover; the unit tests exercise
// the guards here. Keys typed into an edit field are text, never actions, and
// there is deliberately no bulk-accept key — the loop decides one at a time.
window.ReviewKeys = (() => {
  // Tags whose keys are typing, not commands.
  const EDITABLE = /^(INPUT|TEXTAREA|SELECT)$/;

  // ctx: {active, dialogOpen} — the review on screen, and no modal over it.
  // Returns an action object, or null when the key does nothing here.
  const decide = (event, ctx) => {
    if (!ctx || ctx.active !== true || ctx.dialogOpen) return null;
    if (event.metaKey || event.ctrlKey || event.altKey) return null;
    if (EDITABLE.test(event.target?.tagName || "")) return null;
    const key = String(event.key || "").toLowerCase();
    if (key === "j" || key === "arrowdown") return {type: "move", delta: 1};
    if (key === "k" || key === "arrowup") return {type: "move", delta: -1};
    if (key === "a") return {type: "accept"};
    if (key === "r") return {type: "reject"};
    if (key === "e" || key === "enter") return {type: "edit"};
    if (key === "?") return {type: "help"};
    return null;
  };

  // The popover's rows, so the help and the keys never drift apart.
  const SHORTCUTS = [
    ["J / \u2193", "Next suggestion"],
    ["K / \u2191", "Previous suggestion"],
    ["A", "Accept the focused suggestion"],
    ["R", "Reject the focused suggestion"],
    ["E / Enter", "Edit the focused suggestion"],
    ["?", "Show or hide this list"],
    ["Esc", "Cancel an edit or close this list"],
  ];

  return {decide, EDITABLE, SHORTCUTS};
})();