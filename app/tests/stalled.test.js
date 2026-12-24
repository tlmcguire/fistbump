const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/stalled.js'), 'utf8'), {window});
const {Stalled} = window;
const now = Date.parse('2026-03-01T12:00:00Z');
const app = (id, extra = {}) => ({id, status: 'Applied', updated_at: '2026-02-01 12:00:00', position_title: 'Dev', company_name: `Co${id}`, ...extra});
const ids = list => Array.from(list, a => a.id);

test('stalled: only open applications past the threshold with no step ahead', () => {
  const apps = [app(1), app(2, {status: 'Saved'}), app(3, {status: 'Rejected'}), app(4, {archived_at: '2026-02-02'}),
    app(5, {updated_at: '2026-02-20T12:00:00Z'}), app(6, {next_step_date: '2026-03-10'}),
    app(7, {status: 'Interviewing', next_step_date: '2026-02-10'})];
  assert.deepEqual(ids(Stalled.find(apps, now, 21)), [1, 7]);
  assert.deepEqual(ids(Stalled.find(apps, now, 5)), [1, 5, 7]);
  assert.deepEqual(ids(Stalled.find(apps, now, 'junk')), [1, 7]);
});

test('stalled: each application is said once until it changes', () => {
  const list = [app(1), app(2)];
  assert.deepEqual(ids(Stalled.unsaid(list, {1: '2026-02-01 12:00:00'})), [2]);
  assert.deepEqual(ids(Stalled.unsaid(list, {1: '2026-01-01 12:00:00', 2: '2026-02-01 12:00:00'})), [1]);
});

test('stalled: one message for the whole group', () => {
  const m = Stalled.message([app(1), app(2), app(3), app(4)], 21);
  assert.equal(m.title, '4 applications stuck 21+ days');
  assert.equal(m.body, 'Dev at Co1, Dev at Co2, Dev at Co3, 1 more');
});
