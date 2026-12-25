// Shared DOM helpers. Every view builds its elements with el and fill, so these live in one small
// eager script that loads before the views; the view scripts themselves load on first use (see js/app.js).
// All text is set with textContent; nothing from the backend or the user is parsed as HTML.
window.DomHelpers = (() => {
  //el("p", {class: "note"}, "text", child) builds an element. Strings become text nodes.
  const el = (tag, attrs = {}, ...children) => {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(attrs)) {
      if (value === undefined || value === null || value === false) continue;
      if (key === "class") node.className = value;
      else if (key === "text") node.textContent = value;
      else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
      else if (key === "value") node.value = value;
      // CSP blocks style attributes, so style props go through the CSSOM.
      else if (key === "style") for (const decl of String(value).split(";")) {
        const [prop, ...rest] = decl.split(":");
        if (prop && rest.length) node.style.setProperty(prop.trim(), rest.join(":").trim());
      }
      else if (key === "checked" || key === "disabled" || key === "hidden") node[key] = Boolean(value);
      else node.setAttribute(key, value === true ? "" : value);
    }
    for (const child of children.flat(Infinity)) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  };

  //replaceChildren with el()'s rules: arrays are flattened, and null, undefined and false are skipped
  //lists may be nested (a view can return its cards and a footer together), so they are flattened all the way
  const fill = (node, ...children) => node.replaceChildren(...children.flat(Infinity).filter(c => c !== null && c !== undefined && c !== false));

  return {el, fill};
})();