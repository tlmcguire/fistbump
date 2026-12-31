#!/usr/bin/env node
// The CSS dead-rule audit (round 5). Every stylesheet is scanned for class and id selectors, and
// each token is looked for as a substring anywhere the renderer, the e2e suite or the unit tests
// could put it: index.html, every renderer script, every e2e spec, every test. A token found
// anywhere counts as used — the audit is deliberately paranoid, because a rule removed by mistake
// is a visual bug, while a rule kept by mistake is only a few bytes.
//
// Usage:
//   node scripts/css-audit.js          report dead selectors per stylesheet
//   node scripts/css-audit.js --json   machine-readable report
//   node scripts/css-audit.js --prune  delete every rule whose tokens are all dead (the report
//                                      runs first; pruning is the deliberate act the report is for)
//
// Exit code is always 0: the audit reports, it does not gate.
const fs = require('fs');
const path = require('path');

const root = path.join(__dirname, '..');
const stylesDir = path.join(root, 'app', 'renderer', 'styles');

// Everything a class or id could be referenced from. The stylesheets themselves are NOT usage:
// a rule is only live if something outside the CSS names its tokens.
function collectSources(dir, out = [], skip = []) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name.startsWith('.')) continue;
    if (skip.includes(entry.name)) continue;
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) collectSources(full, out, skip);
    else if (/\.(js|html|css)$/.test(entry.name)) out.push(full);
  }
  return out;
}

const usageSources = [
  path.join(root, 'app', 'renderer', 'index.html'),
  ...collectSources(path.join(root, 'app', 'renderer'), [], ['styles']),
  ...collectSources(path.join(root, 'e2e')),
  ...collectSources(path.join(root, 'app', 'tests')),
];
const usage = usageSources.map(file => fs.readFileSync(file, 'utf8')).join('\n');

// Strip CSS comments while keeping a map from cleaned positions back to the original text, so a
// pruned byte range is exact. @media preambles never match a rule (they hold no closing brace
// before the inner rules), so inner rules are audited on their own.
function rulesOf(css) {
  let text = '';
  const map = [];
  for (let i = 0; i < css.length;) {
    if (css.startsWith('/*', i)) {
      const end = css.indexOf('*/', i + 2);
      i = end === -1 ? css.length : end + 2;
      continue;
    }
    text += css[i];
    map.push(i);
    i++;
  }
  const rules = [];
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m;
  while ((m = re.exec(text)) !== null) {
    const start = map[m.index];
    const end = map[m.index + m[0].length - 1] + 1;
    rules.push({ selector: m[1].trim(), body: m[2], start, end });
  }
  return rules;
}

// The class and id tokens a selector names. Pseudo parts (":hover", "::before", ":nth-child(2n)")
// are not tokens; element selectors are not tokens (they are used by construction).
function tokensOf(selector) {
  const tokens = new Set();
  for (const part of selector.split(',')) {
    for (const m of part.matchAll(/[.#][A-Za-z_][\w-]*/g)) tokens.add(m[0]);
  }
  return [...tokens];
}

// A token counts as used when the sources name it — or when they name a base it is plainly built
// from: "skill-key-" in a template (`skill-key-${kind}`) makes every skill-key-* rule suspect,
// and a suspect rule is a kept rule. Prefixes must end in a separator and be at least four
// characters long, so short coincidences do not mark everything used.
function tokenUsed(name, usage) {
  if (usage.includes(name)) return true;
  for (let i = 4; i < name.length; i++) {
    if ((name[i - 1] === '-' || name[i - 1] === '_') && usage.includes(name.slice(0, i))) return true;
  }
  return false;
}

const report = { files: [], deadTokens: new Set(), deadRules: 0, deadBytes: 0, totalRules: 0 };
const prune = process.argv.includes('--prune');
for (const file of fs.readdirSync(stylesDir).filter(name => name.endsWith('.css')).sort()) {
  const cssPath = path.join(stylesDir, file);
  const css = fs.readFileSync(cssPath, 'utf8');
  const dead = [];
  for (const rule of rulesOf(css)) {
    report.totalRules++;
    const tokens = tokensOf(rule.selector);
    if (!tokens.length) continue; // element or universal selectors are always kept
    const unused = tokens.filter(token => !tokenUsed(token.slice(1), usage));
    if (unused.length === tokens.length) {
      // Every token the selector names is missing from every source: the rule can never match.
      dead.push({ selector: rule.selector.slice(0, 100), tokens: unused, bytes: rule.end - rule.start, start: rule.start, end: rule.end });
      report.deadTokens.add(...unused);
      report.deadRules++;
      report.deadBytes += rule.end - rule.start;
    }
  }
  if (prune && dead.length) {
    // Remove the dead byte ranges, latest rule first so earlier offsets stay valid.
    let out = css;
    for (const rule of [...dead].sort((a, b) => b.start - a.start)) {
      out = out.slice(0, rule.start) + out.slice(rule.end);
    }
    fs.writeFileSync(cssPath, out);
  }
  report.files.push({ file, bytes: Buffer.byteLength(css), rules: rulesOf(css).length, dead: dead.length, deadExamples: dead.slice(0, 12) });
}

if (process.argv.includes('--json')) {
  console.log(JSON.stringify({ ...report, deadTokens: [...report.deadTokens].sort() }, null, 2));
} else {
  for (const entry of report.files) {
    console.log(`${entry.file}: ${Math.round(entry.bytes / 1024)} KB, ${entry.rules} rules, ${entry.dead} dead`);
    for (const example of entry.deadExamples) {
      console.log(`  ${example.selector}  (${example.tokens.join(' ')}, ${example.bytes} B)`);
    }
  }
  console.log(`\ntotal: ${report.totalRules} rules, ${report.deadRules} dead (${Math.round(report.deadBytes / 1024)} KB), ${report.deadTokens.size} dead tokens`);
}
