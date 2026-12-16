// Item 65: the salary-breakdown Sankey, shared by the tracker's offer-comparison dialog
// and the jobs list's raw-numbers / visual-diagram toggle. Dependency-free inline SVG:
// static by construction (reduced motion honored), theme tokens only, accessible labels
// and a table fallback in the dialog. The figures are deterministic estimates, not quotes.
(() => {
  const {el} = window.DomHelpers;
  const NS = "http://www.w3.org/2000/svg";
  const svg = (tag, attrs = {}, ...children) => {
    const node = document.createElementNS(NS, tag);
    for (const [key, value] of Object.entries(attrs)) {
      if (value === undefined || value === null || value === false) continue;
      if (key === "text") node.textContent = value;
      else node.setAttribute(key, value === true ? "" : value);
    }
    for (const child of children.flat(Infinity)) {
      if (child === null || child === undefined || child === false) continue;
      node.append(child instanceof Node ? child : document.createTextNode(String(child)));
    }
    return node;
  };
  const money = n => `${n < 0 ? "-" : ""}$${Math.abs(Math.round(n || 0)).toLocaleString()}`;
  const share = (amount, gross) => `${Math.round((amount / gross) * 100)}% of gross`;
  const ribbon = (sx, sy, tx, ty, h, cls) => {
    const mx = (sx + tx) / 2;
    return svg("path", {
      d: `M${sx},${sy} C${mx},${sy} ${mx},${ty} ${tx},${ty} L${tx},${ty + h} C${mx},${ty + h} ${mx},${sy + h} ${sx},${sy + h} Z`,
      class: `sk-ribbon ${cls}`,
    });
  };

  // The tracker dialog remembers the last deduction assumptions; the jobs list reuses
  // them so both views tell the same story about the same saved numbers.
  const ASSUMPTIONS_KEY = "fistbump.compare.deductions";
  const readAssumptions = () => {
    try {
      const v = JSON.parse(localStorage.getItem(ASSUMPTIONS_KEY) || "{}");
      return v && typeof v === "object" ? v : {};
    } catch { return {}; }
  };

  // Client-side mirror of backend cost.BreakdownOf for postings that carry no breakdown:
  // base only, deductions from the saved assumptions, and nothing guessed when absent.
  const breakdownOf = (base, a = {}) => {
    const gross = Math.max(0, Math.round(base || 0));
    const tax = Math.round((gross * (Number(a.tax_percent) || 0)) / 100);
    const retirement = Math.round((gross * (Number(a.retirement_percent) || 0)) / 100);
    const insurance = Math.max(0, Math.round(a.insurance_yearly || 0));
    const deductions = [];
    if (tax > 0) deductions.push({key: "tax", label: "Taxes", amount: tax});
    if (retirement > 0) deductions.push({key: "retirement", label: "Retirement", amount: retirement});
    if (insurance > 0) deductions.push({key: "insurance", label: "Insurance", amount: insurance});
    const total = tax + retirement + insurance;
    return {
      components: gross > 0 ? [{key: "base", label: "Base", amount: gross}] : [],
      gross,
      deductions,
      deductions_total: total,
      net: Math.max(0, gross - total),
    };
  };

  //rounding can leave a stack a pixel or two off its target; hand the remainder to the
  //largest flow so faces tile exactly (shared by the dialog and the compact mini)
  const fixSum = (vals, target) => {
    let mi = 0;
    for (let i = 1; i < vals.length; i++) if (vals[i] > vals[mi]) mi = i;
    const delta = target - vals.reduce((s, v) => s + v, 0);
    if (delta !== 0 && vals.length) vals[mi] = Math.max(1, vals[mi] + delta);
    return vals;
  };

  //the accessible fallback: the same numbers as a real table
  const breakdownTable = offers => {
    const keys = [];
    const addKey = k => { if (!keys.some(x => x.key === k.key)) keys.push(k); };
    offers.forEach(c => { c.breakdown.components.forEach(addKey); c.breakdown.deductions.forEach(addKey); });
    const cell = (c, key) => {
      const node = [...c.breakdown.components, ...c.breakdown.deductions].find(n => n.key === key);
      return node ? money(node.amount) : "\u2014";
    };
    return el("details", {class: "compare-sankey-table"},
      el("summary", {text: "View as table"}),
      el("table", {class: "compare-table"},
        el("thead", {}, el("tr", {},
          el("th", {scope: "col", text: "Item"}),
          ...offers.map(c => el("th", {scope: "col", text: c.label || "Offer"})))),
        el("tbody", {},
          ...keys.map(k => el("tr", {},
            el("th", {scope: "row", text: k.label}),
            ...offers.map(c => el("td", {text: cell(c, k.key)})))),
          el("tr", {class: "compare-emph"},
            el("th", {scope: "row", text: "Gross (est.)"}),
            ...offers.map(c => el("td", {text: money(c.breakdown.gross)}))),
          el("tr", {class: "compare-emph"},
            el("th", {scope: "row", text: "Net (est.)"}),
            ...offers.map(c => el("td", {text: money(c.breakdown.net)}))))));
  };

  const breakdownSankey = cols => {
    const offers = cols.filter(c => c.breakdown && c.breakdown.gross > 0);
    if (!offers.length) return null;
    const maxGross = Math.max(...offers.map(c => c.breakdown.gross));
    const unit = 90 / maxGross; // px per dollar; the largest offer's gross is 90px tall
    const NODE_W = 10, GAP_L = 8, GAP_R = 16, X_L = 112, X_M = 296, X_R = 480, W = 640;
    const blocks = offers.map(c => {
      const bd = c.breakdown;
      const h = Math.max(2, Math.round(bd.gross * unit));
      //one thickness per flow: the cap and the ribbon it carries are the same
      //width with square corners, so a stream never ends in a wider stub
      //rounding can leave a stack a pixel or two off the gross scale; hand the
      //remainder to the largest flow so both faces tile the bar exactly
      const comps = fixSum(bd.components.map(x => Math.max(4, Math.round(x.amount * unit))), h);
      const outNh = fixSum([...bd.deductions, {key: "net", label: "Net (est.)", amount: bd.net}]
        .map(x => Math.max(4, Math.round(x.amount * unit))), h);
      const outs = [...bd.deductions, {key: "net", label: "Net (est.)", amount: bd.net}]
        .map((x, i) => ({node: x, nh: outNh[i]}));
      //the side stacks breathe; the gross node stays true to its value and centers
      //against them, so every ribbon curves from a spread column into a compact one
      const sumL = comps.reduce((s, v) => s + v, 0);
      const sumR = outs.reduce((s, x) => s + x.nh, 0);
      const stackH = Math.max(
        sumL + Math.max(0, comps.length - 1) * GAP_L,
        sumR + Math.max(0, outs.length - 1) * GAP_R);
      const grossTop = Math.max(0, (stackH - h) / 2);
      //flows tile contiguously onto each face of the gross bar, centered on it
      const faceL = grossTop + (h - sumL) / 2;
      const faceR = grossTop + (h - sumR) / 2;
      const leftNodes = [], ribbonsL = [], rightNodes = [], ribbonsR = [], leftLabels = [], rightLabels = [];
      let sy = 0, tL = 0;
      bd.components.forEach((comp, i) => {
        const ch = comps[i];
        leftNodes.push(svg("g", {},
          svg("rect", {x: X_L, y: sy, width: NODE_W, height: ch, class: `sk-node ${comp.key === "base" ? "sk-comp" : "sk-comp-alt"}`},
            svg("title", {text: `${comp.label}: ${money(comp.amount)} \u00b7 ${share(comp.amount, bd.gross)}`})
          )
        ));
        leftLabels.push({y: sy + ch / 2, name: comp.label, amount: money(comp.amount)});
        ribbonsL.push(ribbon(X_L + NODE_W - 0.5, sy, X_M + 0.5, faceL + tL, ch, comp.key === "base" ? "sk-ribbon-comp" : "sk-ribbon-comp-alt"));
        sy += ch + GAP_L;
        tL += ch;
      });
      let ry = 0, rT = 0;
      outs.forEach(({node, nh}) => {
        const isNet = node.key === "net";
        rightNodes.push(svg("g", {},
          svg("rect", {x: X_R, y: ry, width: NODE_W, height: nh,
            class: `sk-node ${isNet ? "sk-net" : "sk-deduct"}`},
            svg("title", {text: isNet
              ? `Net (est.): ${money(bd.net)} of ${money(bd.gross)} gross`
              : `${node.label}: ${money(node.amount)} \u00b7 ${share(node.amount, bd.gross)}`})
          )
        ));
        rightLabels.push({y: ry + nh / 2, name: node.label, amount: `${isNet ? "" : "\u2212"}${money(node.amount)}`});
        ribbonsR.push(ribbon(X_M + NODE_W - 0.5, faceR + rT, X_R + 0.5, ry, nh, isNet ? "sk-ribbon-net" : "sk-ribbon-deduct"));
        ry += nh + GAP_R;
        rT += nh;
      });
      //pack labels per side so tiny nodes never stack their text on top of each other
      const pack = labels => {
        let prev = -Infinity;
        for (const l of labels) { l.y = Math.max(l.y, prev + 12); prev = l.y; }
      };
      pack(leftLabels);
      pack(rightLabels);
      for (const l of leftLabels) leftNodes.push(svg("text",
        {x: X_L - 8, y: l.y + 4, "text-anchor": "end", class: "sk-label"},
        svg("tspan", {class: "sk-label-name", text: l.name}),
        svg("tspan", {dx: 4, class: "sk-label-amt", text: l.amount})));
      for (const l of rightLabels) rightNodes.push(svg("text",
        {x: X_R + NODE_W + 8, y: l.y + 4, class: "sk-label"},
        svg("tspan", {class: "sk-label-name", text: l.name}),
        svg("tspan", {dx: 4, class: "sk-label-amt", text: l.amount})));
      const bottom = Math.max(stackH, grossTop + h, ...leftLabels.map(l => l.y), ...rightLabels.map(l => l.y));
      const diagram = svg("svg", {
        viewBox: `0 0 ${W} ${bottom + 10}`, class: "sankey-svg", role: "img",
        "aria-label": `Salary breakdown for ${c.label}: gross ${money(bd.gross)}, estimated net ${money(bd.net)}`,
      },
        ribbonsL, ribbonsR,
        svg("rect", {x: X_M, y: grossTop, width: NODE_W, height: h, class: "sk-node sk-gross"},
          svg("title", {text: `Gross (est.): ${money(bd.gross)}`})),
        leftNodes, rightNodes);
      return el("div", {class: "sankey-block"},
        el("div", {class: "sankey-head"},
          el("strong", {text: c.label || "Offer"}),
          el("span", {class: "sankey-figs", text: `Gross ${money(bd.gross)} \u00b7 Net (est.) ${money(bd.net)}`})),
        diagram);
    });
    return el("div", {class: "compare-sankey"},
      el("h3", {class: "compare-sankey-title", text: "Salary breakdown (est.)"}),
      ...blocks,
      breakdownTable(offers));
  };

  // Compact variant for the jobs list: no labels, one row of a shared scale, the same
  // caps-and-ribbons geometry squeezed into a 236px column. Numbers live in tooltips
  // and the aria-label so nothing is lost when the raw pay text is toggled away.
  const miniSvg = (base, a = {}, unit) => {
    const bd = breakdownOf(base, a);
    if (bd.gross <= 0 || !(unit > 0)) return null;
    const h = Math.max(4, Math.round(bd.gross * unit));
    const NODE_W = 8, X_L = 4, X_M = 84, X_R = 164, W = 236;
    const outs = [...bd.deductions, {key: "net", label: "Net (est.)", amount: bd.net}];
    //the right stack fits inside the bar: its content is scaled to the room left after
    //the gaps, so the compact diagram never overhangs the gross node the way the
    //dialog's breathing room can; bands tile the bar face flush end to end
    const gap = h < 12 ? 0 : 3;
    const floor = h < 10 ? 1 : 2;
    const usable = Math.max(2, h - Math.max(0, outs.length - 1) * gap);
    const sumOut = Math.max(1, bd.deductions_total + bd.net);
    const nh = fixSum(outs.map(x => Math.max(floor, Math.round(x.amount * (usable / sumOut)))), usable);
    const nodes = [], ribbons = [];
    nodes.push(svg("g", {},
      svg("rect", {x: X_L, y: 0, width: NODE_W, height: h, class: "sk-node sk-comp"},
        svg("title", {text: `Base: ${money(bd.gross)}`}
        )
      )
    ));
    nodes.push(svg("g", {},
      svg("rect", {x: X_M, y: 0, width: NODE_W, height: h, class: "sk-node sk-gross"},
        svg("title", {text: `Gross (est.): ${money(bd.gross)}`}
        )
      )
    ));
    ribbons.push(ribbon(X_L + NODE_W - 0.5, 0, X_M + 0.5, 0, h, "sk-ribbon-comp"));
    let ry = 0;
    outs.forEach((node, i) => {
      const isNet = node.key === "net";
      nodes.push(svg("g", {},
        svg("rect", {x: X_R, y: ry, width: NODE_W, height: nh[i],
          class: `sk-node ${isNet ? "sk-net" : "sk-deduct"}`},
          svg("title", {text: isNet
            ? `Net (est.): ${money(bd.net)} of ${money(bd.gross)} gross`
            : `${node.label}: ${money(node.amount)} \u00b7 ${share(node.amount, bd.gross)}`}
          )
        )
      ));
      ribbons.push(ribbon(X_M + NODE_W - 0.5, ry, X_R + 0.5, ry, nh[i], isNet ? "sk-ribbon-net" : "sk-ribbon-deduct"));
      ry += nh[i] + gap;
    });
    return svg("svg", {
      viewBox: `0 0 ${W} ${h + 6}`, class: "jl3-mini", role: "img",
      "aria-label": `Compensation breakdown: gross ${money(bd.gross)}, estimated net ${money(bd.net)}`,
    }, ribbons, nodes);
  };

  window.Sankey = {
    money, share, ribbon, svg,
    ASSUMPTIONS_KEY, readAssumptions, breakdownOf,
    breakdownSankey, miniSvg,
  };
})();