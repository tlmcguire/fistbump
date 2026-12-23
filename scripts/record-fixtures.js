#!/usr/bin/env node
// Re-records the connector replay fixtures (item 63).
//
//   node scripts/record-fixtures.js            # record every "recorded" entry
//   node scripts/record-fixtures.js greenhouse-list lever-list   # only these
//
// Reads backend/internal/connectors/replay/manifest.json, fetches each recorded
// URL once, trims it to a few postings and writes it where the Go replayer looks.
// Entries marked "hand-built" are never fetched. Only public job-board endpoints
// are read; nothing is sent beyond a plain GET.
'use strict';
const fs = require('fs');
const path = require('path');

const DIR = path.join(__dirname, '..', 'backend', 'internal', 'connectors', 'replay');
const UA = 'fistbump/0.6 (local job application assistant)';

// fixtureName must match replay.fileName in Go.
function fixtureName(rawUrl) {
  const u = new URL(rawUrl);
  const key = (u.pathname + u.search) || '/';
  return u.host.toLowerCase() + '/' + key.replace(/[^A-Za-z0-9.-]/g, '_') + '.fixture';
}

function trimJSON(text, entry, keep) {
  const doc = JSON.parse(text);
  if (entry.trim === undefined) return JSON.stringify(doc, null, 1);
  if (entry.trim === '') {
    if (Array.isArray(doc)) return JSON.stringify(doc.slice(0, keep), null, 1);
    return JSON.stringify(doc, null, 1);
  }
  if (Array.isArray(doc[entry.trim])) doc[entry.trim] = doc[entry.trim].slice(0, keep);
  // A trimmed list must not promise more pages than the fixture holds.
  if ('nextCursor' in doc) doc.nextCursor = '';
  if ('totalFound' in doc && Array.isArray(doc[entry.trim])) doc.totalFound = doc[entry.trim].length;
  if (doc.links && typeof doc.links === 'object') doc.links.next = null;
  if (doc.meta && typeof doc.meta === 'object') { doc.meta.current_page = 1; doc.meta.last_page = 1; }
  return JSON.stringify(doc, null, 1);
}

function trimXML(text, entry, keep) {
  const re = new RegExp('<' + entry.xmlTag + '>[\\s\\S]*?</' + entry.xmlTag + '>', 'g');
  const all = text.match(re) || [];
  const first = text.indexOf(all[0]);
  const last = text.lastIndexOf(all[all.length - 1]) + all[all.length - 1].length;
  return text.slice(0, first) + all.slice(0, keep).join('\n  ') + text.slice(last);
}

function dig(doc, p) {
  return p.split('.').reduce((v, k) => (v == null ? v : v[k]), doc);
}

async function main() {
  const manifest = JSON.parse(fs.readFileSync(path.join(DIR, 'manifest.json'), 'utf8'));
  const only = new Set(process.argv.slice(2));
  const raw = {}; // untrimmed bodies by id, for urlFrom lookups
  let failed = 0;
  for (const entry of manifest.fixtures) {
    if (entry.kind !== 'recorded') continue;
    if (only.size && !only.has(entry.id)) continue;
    let url = entry.url;
    if (entry.urlFrom) {
      const src = raw[entry.urlFrom.fixture];
      if (!src) { console.error(`${entry.id}: needs ${entry.urlFrom.fixture} recorded first`); failed++; continue; }
      url = entry.urlFrom.template.replace('{}', encodeURIComponent(dig(JSON.parse(src), entry.urlFrom.path)));
    }
    const res = await fetch(url, { headers: { 'User-Agent': UA, Accept: entry.xmlTag ? 'application/xml' : 'application/json' } });
    if (!res.ok) { console.error(`${entry.id}: HTTP ${res.status} for ${url}`); failed++; continue; }
    const text = await res.text();
    raw[entry.id] = text;
    const body = entry.xmlTag ? trimXML(text, entry, manifest.keep) : trimJSON(text, entry, manifest.keep);
    const file = path.join(DIR, 'testdata', fixtureName(url));
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, body.endsWith('\n') ? body : body + '\n');
    console.log(`${entry.id}: ${url} -> ${path.relative(DIR, file)} (${body.length} bytes)`);
  }
  process.exit(failed ? 1 : 0);
}

if (require.main === module) main();
module.exports = { fixtureName };
