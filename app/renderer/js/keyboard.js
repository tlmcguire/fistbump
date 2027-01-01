// keyboard navigation helpers shared by menus, lists and dialogs.
// step() is the wrap-around index math every arrow-key list uses; stack is the
// Escape layering: the topmost open layer (palette, dialog, menu) closes first.
window.Keyboard = {
  step: (current, delta, length) =>
    length <= 0 ? -1 : current < 0 ? (delta > 0 ? 0 : length - 1) : ((current + delta) % length + length) % length,
  stack: (() => {
    const layers = [];
    let wired = false;
    const wire = () => {
      if (wired) return;
      wired = true;
      document.addEventListener("keydown", event => {
        if (event.key !== "Escape" || !layers.length) return;
        const top = layers[layers.length - 1];
        if (!top) return;
        event.preventDefault();
        event.stopPropagation();
        top.close();
      }, true);
    };
    return {
      push: (close) => {
        wire();
        const layer = { close: () => { const i = layers.indexOf(layer); if (i >= 0) layers.splice(i, 1); close(); } };
        layers.push(layer);
        return layer;
      },
      pop: () => layers.pop(),
      remove: (layer) => { const i = layers.indexOf(layer); if (i >= 0) layers.splice(i, 1); },
      top: () => layers[layers.length - 1] || null,
      size: () => layers.length,
      clear: () => { layers.length = 0; },
    };
  })(),
  focusables: (root) =>
    [...root.querySelectorAll('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])')]
      .filter(node => node.offsetParent !== null),
};
