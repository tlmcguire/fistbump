// Search operators (item 131): AND, OR, NOT (in capitals), skill: and site:. They are moved into the filters that
// already do the work (the advanced title query, required skills, source or company), so the person sees how the
// words were read and a saved search keeps the same meaning. Text without an operator, or that cannot be read,
// is left exactly as typed.
window.SearchOperators = (() => {
  const TOKEN = /(?:(skill|site):)?(?:"([^"]+)"|([^\s,"()]+))|(,)|(\S)/g;
  const parse = (text, sources = []) => {
    const out = {keywords: [], title_expression: "", skills: [], source: "", company: ""};
    const groups = [[]];
    let negate = false, used = false, pending = false;
    for (const [, field, quoted, bare, comma, stray] of String(text || "").matchAll(TOKEN)) {
      if (stray) return null; //a parenthesis or an unmatched quote
      if (comma) continue;
      const word = quoted || bare;
      if (!field && !quoted && (word === "AND" || word === "OR" || word === "NOT")) {
        used = true;
        if (word === "NOT") { if (negate) return null; negate = true; continue; }
        if (negate || pending || !groups.at(-1).length) return null;
        pending = true;
        if (word === "OR") groups.push([]);
        continue;
      }
      if (field) {
        if (negate) return null;
        used = true;
        if (field === "skill") out.skills.push(word);
        else if (sources.includes(word.toLowerCase())) out.source = word.toLowerCase();
        else out.company = word;
        continue;
      }
      if (/^(skill|site):$/.test(word)) return null;
      groups.at(-1).push({word, negate});
      negate = pending = false;
    }
    if (!used || negate || pending) return null;
    const terms = groups.flat();
    out.keywords = terms.filter(t => !t.negate).map(t => t.word);
    if (groups.some(g => g.length && g.every(t => t.negate))) return null; //NOT needs something to search for
    if (terms.length && (groups.length > 1 || terms.length > 1)) {
      const show = t => `${t.negate ? "-" : ""}${/\s/.test(t.word) ? `"${t.word}"` : t.word}`;
      out.title_expression = groups.map(g => g.map(show).join(" ")).join(" OR ");
      if (out.title_expression.length > 300) return null;
    }
    return out;
  };
  //the sentence shown under the search box
  const describe = p => [
    p.keywords.length ? `Keywords: ${p.keywords.join(", ")}` : "",
    p.title_expression ? `Titles: ${p.title_expression}` : "",
    p.skills.length ? `Skills: ${p.skills.join(", ")}` : "",
    p.source ? `Source: ${p.source}` : "",
    p.company ? `Company: ${p.company}` : "",
  ].filter(Boolean).join(" \u00b7 ");
  return {parse, describe};
})();
