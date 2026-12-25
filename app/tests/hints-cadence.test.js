const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'hints.js'), 'utf8'), {window});
const {followUps, cadence} = window.Hints;
const now = Date.parse('2026-01-20T12:00:00');
const apps = [
  {id: 1, status: 'Applied', date_applied: '2026-01-10'},
  {id: 2, status: 'Interviewing', updated_at: '2026-01-17T09:00:00Z'},
];

test('the defaults nudge only applied jobs, as before', () => {
  assert.deepEqual([...followUps(apps, now, cadence({}))].map(x => x.app.id), [1]);
});

test('a stage delay changes when its nudge is due', () => {
  assert.deepEqual([...followUps(apps, now, cadence({'followup.interviewing_days': 2}))].map(x => x.app.id), [1, 2]);
  assert.deepEqual([...followUps(apps, now, cadence({'followup.applied_days': 30, 'followup.interviewing_days': 5}))], []);
});
