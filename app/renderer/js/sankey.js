// Item 65: the salary-breakdown Sankey, shared by the tracker's offer-comparison dialog
// and the Find tab's pay toggle. Dependency-free inline SVG:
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

  // Item 65: the monthly pay flow, drawn from the cost analysis's own lifestyle figures
  // so the diagram reflects the section's tables exactly. Pay per month splits into taxes
  // and take-home; take-home splits into living costs and what is left over. Same
  // aesthetic as the compare dialog: S-ribbons, square caps exactly as wide as their
  // flow, gaps between stacks, stacks tiling their source bar to the pixel.
  const costFlow = l => {
    if (!l || !(l.gross_monthly > 0)) return null;
    const g = l.gross_monthly;
    const tax = Math.max(0, l.tax_monthly);
    const net = Math.max(0, l.net_monthly);
    const costs = Math.max(0, l.cost_monthly);
    const short = l.left_monthly < 0;
    const left = Math.abs(l.left_monthly);
    const unit = 72 / g; //the pay bar is 72px tall
    const NODE_W = 10, GAP = 14, X0 = 60, X1 = 205, X2 = 350, X3 = 495, X4 = 640, W = 700;
    const TOP = 36; //room for the two-line label row above the nodes
    const hg = Math.max(4, Math.round(g * unit));
    //stacks tile their source exactly; the remainder goes to the largest flow
    const ht = fixSum([Math.max(2, Math.round(tax * unit)), Math.max(2, Math.round(net * unit))], hg);
    const hl = fixSum([Math.max(2, Math.round(costs * unit)), Math.max(2, Math.round(left * unit))], ht[1]);
    const topTH = ht[0] + GAP; //take-home hangs a gap below taxes
    const topL = topTH + hl[0] + GAP; //what is left hangs a gap below living costs
    const bottom = Math.max(hg, topTH + ht[1], topL + hl[1]);
    const cap = (x, y, h, cls, title) => svg("g", {},
      svg("rect", {x, y: y + TOP, width: NODE_W, height: h, class: `sk-node ${cls}`},
        svg("title", {text: title})));
    const nodes = [
      cap(X0, 0, hg, "sk-comp", `Pay per month: ${money(g)} before tax`),
      cap(X1, 0, ht[0], "sk-deduct", `Taxes (${l.tax_rate}%): \u2212${money(tax)}`),
      cap(X2, topTH, ht[1], "sk-net", `Take-home: ${money(net)} after tax`),
      cap(X3, topTH, hl[0], "sk-deduct", `Living costs: \u2212${money(costs)} a month`),
      cap(X4, topL, hl[1], short ? "sk-deduct" : "sk-net",
        short ? `Short by: ${money(left)} a month` : `Left over: ${money(left)} a month`),
    ];
    const ribbons = [
      ribbon(X0 + NODE_W - 0.5, TOP, X1 + 0.5, TOP, ht[0], "sk-ribbon-deduct"),
      ribbon(X0 + NODE_W - 0.5, TOP + ht[0], X2 + 0.5, TOP + topTH, ht[1], "sk-ribbon-net"),
      ribbon(X2 + NODE_W - 0.5, TOP + topTH, X3 + 0.5, TOP + topTH, hl[0], "sk-ribbon-deduct"),
      ribbon(X2 + NODE_W - 0.5, TOP + topTH + hl[0], X4 + 0.5, TOP + topL, hl[1], short ? "sk-ribbon-deduct" : "sk-ribbon-net"),
    ];
    //labels sit above their node, two lines — muted name over bold amount — so even a
    //long amount cannot run off the canvas or into its neighbour
    const label = (x, name, amount) => {
      const cx = x + NODE_W / 2;
      return svg("text",
        {x: cx, y: TOP - 22, "text-anchor": "middle", class: "sk-label"},
        svg("tspan", {class: "sk-label-name", text: name}),
        svg("tspan", {x: cx, dy: 13, class: "sk-label-amt", text: amount}));
    };
    const labels = [
      label(X0, "Pay per month", money(g)),
      label(X1, `Taxes (${l.tax_rate}%)`, `\u2212${money(tax)}`),
      label(X2, "Take-home", money(net)),
      label(X3, "Living costs", `\u2212${money(costs)}`),
      label(X4, short ? "Short by" : "Left over", money(left)),
    ];
    return svg("svg", {
      viewBox: `0 0 ${W} ${bottom + TOP + 8}`, class: "cost-flow-svg", role: "img",
      "aria-label": `Monthly pay flow: pay ${money(g)}, taxes ${money(tax)}, take-home ${money(net)}, living costs ${money(costs)}, ${short ? `short by ${money(left)}` : `left over ${money(left)}`} a month`,
    }, ribbons, nodes, labels);
  };

  window.Sankey = {
    money, share, ribbon, svg,
    ASSUMPTIONS_KEY, readAssumptions, breakdownOf,
    breakdownSankey, costFlow,
  };
})();