#!/usr/bin/env node
// The dependency audit behind the release gate. It runs the three scanners and fails when any of them
// finds something it should not ship with, or cannot run at all (an audit that did not happen is not a pass).
//
//   Go     govulncheck (pinned), source mode: only vulnerabilities the code can actually call count.
//   JS     npm audit: high and critical (the app ships one runtime package, the rest build and test it).
//   Rust   cargo audit: every vulnerability. RustSec advisories do not all carry a severity, so none is waved
//          through by guessing it; "unmaintained" and "unsound" notices are reported, not gated.
//
// Accepted findings live in docs/audit-allowlist.json with a reason and an expiry date.
//
//   node scripts/audit.js [--json dist/audit.json] [--skip go,npm,cargo]
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const root = path.join(__dirname, '..');
const GOVULNCHECK = 'golang.org/x/vuln/cmd/govulncheck@v1.1.4';

// A finding: {tool, id, package, title, severity, fixed}. severity is "high"/"critical" for a gating npm
// finding, or "vuln" where the scanner gives none.

// govulncheck -json prints a stream of JSON objects. A finding whose first frame names a function is called
// by this code; one with only a module or package frame is in a dependency we never reach.
function parseGovulncheck(text) {
  const msgs = [];
  const dec = text.trim();
  let depth = 0, start = -1;
  for (let i = 0; i < dec.length; i++) {
    const ch = dec[i];
    if (ch === '"') { i++; while (i < dec.length && dec[i] !== '"') i += dec[i] === '\\' ? 2 : 1; }
    else if (ch === '{') { if (depth++ === 0) start = i; }
    else if (ch === '}' && --depth === 0) msgs.push(JSON.parse(dec.slice(start, i + 1)));
  }
  const titles = new Map(msgs.filter(m => m.osv).map(m => [m.osv.id, m.osv.summary]));
  const found = new Map();
  for (const m of msgs) {
    const f = m.finding;
    if (!f || !f.trace || !f.trace.length || !f.trace[0].function) continue;
    if (!found.has(f.osv)) {
      found.set(f.osv, {tool: 'go', id: f.osv, package: f.trace[0].module || 'stdlib', title: titles.get(f.osv) || '',
        severity: 'vuln', fixed: f.fixed_version || ''});
    }
  }
  return [...found.values()];
}

// npm audit --json (report version 2): one entry per vulnerable package, with its worst severity.
function parseNpmAudit(report) {
  const out = [];
  for (const [name, v] of Object.entries(report.vulnerabilities || {})) {
    if (v.severity !== 'high' && v.severity !== 'critical') continue;
    const via = (v.via || []).find(x => typeof x === 'object') || {};
    out.push({tool: 'npm', id: via.url ? via.url.split('/').pop() : name, package: name, title: via.title || `${name} is vulnerable`,
      severity: v.severity, fixed: v.fixAvailable && v.fixAvailable.version ? v.fixAvailable.version : ''});
  }
  return out;
}

function parseCargoAudit(report) {
  return ((report.vulnerabilities && report.vulnerabilities.list) || []).map(v => ({
    tool: 'cargo', id: v.advisory.id, package: `${v.package.name} ${v.package.version}`, title: v.advisory.title, severity: 'vuln',
    fixed: (v.versions && v.versions.patched || []).join(', '),
  }));
}

// The allowlist: an entry counts only until its expiry date. Returns {kept, accepted, expired}.
function applyAllowlist(findings, allowlist, today = new Date().toISOString().slice(0, 10)) {
  const entries = (allowlist && allowlist.accepted) || [];
  const live = new Map(), expired = new Map();
  for (const e of entries) {
    if (!e.id || !e.reason || !/^\d{4}-\d{2}-\d{2}$/.test(e.expires || '')) throw new Error(`audit allowlist entry needs id, reason and expires (YYYY-MM-DD): ${JSON.stringify(e)}`);
    (e.expires >= today ? live : expired).set(e.id, e);
  }
  const kept = [], accepted = [], expiredHit = [];
  for (const f of findings) {
    if (live.has(f.id)) accepted.push({...f, reason: live.get(f.id).reason});
    else { kept.push(f); if (expired.has(f.id)) expiredHit.push(f.id); }
  }
  return {kept, accepted, expired: expiredHit};
}

function run(cmd, args, opts = {}) {
  const r = spawnSync(cmd, args, {encoding: 'utf8', maxBuffer: 256 << 20, shell: process.platform === 'win32', ...opts});
  return {code: r.status, out: r.stdout || '', err: r.stderr || '', failed: r.error};
}

const scanners = {
  go() {
    const r = run('go', ['run', GOVULNCHECK, '-json', './...'], {cwd: path.join(root, 'backend')});
    if (r.failed || (r.code !== 0 && !r.out.includes('"config"'))) throw new Error(`govulncheck did not run: ${r.failed || r.err.trim().split('\n').pop()}`);
    return parseGovulncheck(r.out);
  },
  npm() {
    const r = run('npm', ['audit', '--json'], {cwd: root});
    let report;
    try { report = JSON.parse(r.out); } catch { throw new Error(`npm audit did not run: ${r.err.trim().split('\n').pop() || 'no output'}`); }
    if (report.error) throw new Error(`npm audit did not run: ${report.error.summary || report.error.code}`);
    return parseNpmAudit(report);
  },
  cargo() {
    const r = run('cargo', ['audit', '--json'], {cwd: path.join(root, 'src-tauri')});
    let report;
    try { report = JSON.parse(r.out); } catch { throw new Error(`cargo audit did not run (is cargo-audit installed? cargo install cargo-audit --locked): ${r.err.trim().split('\n').pop() || 'no output'}`); }
    return parseCargoAudit(report);
  },
};

function main(argv) {
  const opt = name => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : undefined; };
  const skip = new Set((opt('--skip') || '').split(',').filter(Boolean));
  const allowlist = JSON.parse(fs.readFileSync(path.join(root, 'docs', 'audit-allowlist.json'), 'utf8'));
  const findings = [], notRun = [];
  for (const [name, scan] of Object.entries(scanners)) {
    if (skip.has(name)) { notRun.push(`${name}: skipped`); continue; }
    process.stdout.write(`${name}: scanning...\n`);
    try { findings.push(...scan()); } catch (err) { notRun.push(`${name}: ${err.message}`); }
  }
  const {kept, accepted, expired} = applyAllowlist(findings, allowlist);
  const report = {ok: !kept.length && !notRun.length, findings: kept, accepted, expired_allowlist_entries: expired, not_run: notRun};
  const jsonOut = opt('--json');
  if (jsonOut) { fs.mkdirSync(path.dirname(path.resolve(root, jsonOut)), {recursive: true}); fs.writeFileSync(path.resolve(root, jsonOut), JSON.stringify(report, null, 2) + '\n'); }
  for (const f of kept) console.log(`FAIL ${f.tool} ${f.id} ${f.package}: ${f.title}${f.fixed ? ` (fixed in ${f.fixed})` : ''}`);
  for (const a of accepted) console.log(`accepted ${a.tool} ${a.id} ${a.package}: ${a.reason}`);
  for (const e of expired) console.log(`allowlist entry ${e} has expired and no longer covers its finding`);
  for (const n of notRun) console.log(`NOT AUDITED ${n}`);
  console.log(report.ok ? 'Audit passed: no un-accepted findings, every scanner ran.' : 'Audit FAILED.');
  return report.ok ? 0 : 1;
}

module.exports = {parseGovulncheck, parseNpmAudit, parseCargoAudit, applyAllowlist};

if (require.main === module) process.exit(main(process.argv.slice(2)));
