// Round 5 follow-up: the jobs-list search bars merged into one, and the local FTS5 search
// lives under FistBumpAPI.localSearch so it cannot clobber the semantic board search
// (FistBumpAPI.search -> connectors.search, the opt-in downloaded model). The Find tab and
// the Home prewarm call FistBumpAPI.search as a function; this regression pins both names.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const read = rel => fs.readFileSync(path.join(__dirname, '..', 'renderer', rel), 'utf8');

test('FistBumpAPI.search stays the semantic board search; local FTS5 lives under localSearch', () => {
  const api = read('js/api.js');
  assert.ok(!api.includes('FistBumpAPI.search = wrap('), 'api.js must not reassign FistBumpAPI.search to a wrap namespace');
  assert.ok(/async search\(query\)/.test(api), 'api.js should define the semantic search method');
  assert.ok(api.includes('window.api.connectors.search(query)'), 'the semantic search should go through connectors.search (the downloaded model)');
  assert.ok(api.includes('FistBumpAPI.localSearch'), 'api.js should expose localSearch for the FTS5 search');
  assert.ok(api.includes('window.api.search.local(q, limit)'), 'localSearch should call the bridge search.local');
  assert.ok(read('js/tauri-bridge.js').includes("local: (q, limit) => call('search:local', { q, limit })"), 'the bridge should keep the search.local channel function');
});

test('the Find tab and Home prewarm still call FistBumpAPI.search as a function', () => {
  assert.ok(read('views/job-parser/job-parser.js').includes('FistBumpAPI.search({'), 'job-parser.js should call FistBumpAPI.search(query-object)');
  assert.ok(read('js/app.js').includes('FistBumpAPI.search(query)'), 'app.js prewarm should call FistBumpAPI.search(query)');
});

test('jobs-list has one merged search bar wired to localSearch', () => {
  const jl = read('views/jobs-list/jobs-list.js');
  assert.ok(!jl.includes('jl3-fulltext'), 'the separate full-text bar should be gone');
  const bars = jl.match(/class: "jl3-filter"/g) || [];
  assert.equal(bars.length, 1, 'exactly one merged filter bar');
  assert.ok(jl.includes('api().localSearch(q)'), 'the merged bar should query localSearch');
  assert.ok(!jl.includes('search.local('), 'no direct search.local call left');
  assert.ok(jl.includes('Filter by company, title, or full text'), 'the hint should describe the merged behavior');
});