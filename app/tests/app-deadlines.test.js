const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/app-deadlines.js'), 'utf8'), {window});
const now = Date.parse('2026-12-20T12:00:00Z');
const run = apps => Array.from(window.AppDeadlines.items(apps, '2026-12-20', now), i => i.app.id);

test('deadlines: saved applications closing within a week, soonest first', () => {
  const app = (id, deadline, extra = {}) => ({id, deadline, status: 'Saved', ...extra});
  assert.deepEqual(run([app(1, '2026-12-27'), app(2, '2026-12-19'), app(3, '2026-12-28'),
    app(4, '2026-12-21', {status: 'Applied'}), app(5, '2026-12-21', {archived_at: 'x'}), app(6, null)]), [2, 1]);
});

test('deadlines: quiet interviews are listed until something is scheduled', () => {
  const app = (id, updated_at, next_step_date = null) => ({id, updated_at, next_step_date, status: 'Interviewing'});
  assert.deepEqual(run([app(1, '2026-12-01T00:00:00Z'), app(2, '2026-12-15T00:00:00Z'),
    app(3, '2026-12-01T00:00:00Z', '2026-12-22')]), [1]);
});
