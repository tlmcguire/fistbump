const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/pico-events.js'), 'utf8'), {window});
const {PicoEvents} = window;
const now = new Date(2026, 0, 7, 12);
const app = (id, date, status = 'Interviewing') => ({id, status, next_step_date: date});

test('pico: the nearest interview today or tomorrow', () => {
  assert.equal(PicoEvents.interview([app(1, '2026-01-08'), app(2, '2026-01-07')], now).id, 'interview-2-2026-01-07');
  assert.equal(PicoEvents.interview([app(1, '2026-01-08')], now).title, 'Interview tomorrow');
  assert.equal(PicoEvents.interview([app(1, '2026-01-20'), app(2, '2026-01-07', 'Applied')], now), null);
});

test('pico: a streak needs two weeks, or one when lively', () => {
  const goal = {goal: 5, met: true, streak: 1};
  assert.equal(PicoEvents.streak(goal, 'standard', now), null);
  assert.equal(PicoEvents.streak(goal, 'lively', now).id, 'goal-2026-01-05');
  assert.equal(PicoEvents.streak({...goal, met: false, streak: 3}, 'lively', now), null);
});
