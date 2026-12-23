// Item 95: the one sentence the "Why applications stop" block may say, and the strings around it.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const src = fs.readFileSync(path.join(__dirname, '..', 'renderer', 'views', 'tracker', 'rejection.js'), 'utf8');
const sandbox = { window: {}, localStorage: { getItem: () => null, setItem() {} } };
vm.createContext(sandbox);
vm.runInContext(src, sandbox);
const R = sandbox.window.TrackerRejection;

const stats = (counts) => {
  const reasons = Object.entries(counts).map(([reason, count]) => ({ reason, count }));
  const total = reasons.reduce((n, r) => n + r.count, 0);
  reasons.sort((a, b) => b.count - a.count);
  reasons.forEach((r) => { r.share = Math.round((r.count / total) * 1000) / 1000; });
  return { total, reasons, stopped_after: [] };
};

test('no insight under ten rejections, however lopsided', () => {
  assert.equal(R.insight(stats({ compensation: 9 })), null);
});

test('a clear leader at ten or more is named with its counts', () => {
  assert.equal(R.insight(stats({ compensation: 6, no_response: 3, unknown: 1 })),
    'Compensation is the most common reason: 6 of 10 rejections (60%).');
});

test('a close race, a weak lead, or a leader of "unknown" or "other" says nothing', () => {
  assert.equal(R.insight(stats({ compensation: 4, no_response: 3, unknown: 3 })), null);          // margin of one
  assert.equal(R.insight(stats({ compensation: 3, no_response: 1, culture_or_fit: 1, withdrew: 1, position_filled: 1, overqualified: 1, skills_mismatch: 1, timing_or_headcount: 1, location_or_work_mode: 1 })), null); // 3 of 11
  assert.equal(R.insight(stats({ unknown: 8, compensation: 2 })), null);
  assert.equal(R.insight(stats({ other: 8, compensation: 2 })), null);
});

test('every taxonomy id the API accepts has a label here', () => {
  const go = fs.readFileSync(path.join(__dirname, '..', '..', 'backend', 'internal', 'store', 'rejection.go'), 'utf8');
  const ids = [...go.matchAll(/"([a-z_]+)"/g)].map((m) => m[1]);
  assert.equal(ids.length, 12);
  assert.deepEqual(R.REASONS.map((r) => r.id), ids);
});
