// Theme auto-scheduling (item 71): the time-boundary logic in js/theme-schedule.js, and how prefs.js uses it
// to pick the theme, switch it live at the boundary, and turn the schedule off when a theme is picked by hand.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');
const read = rel => fs.readFileSync(path.join(renderer, rel), 'utf8');
const TS = require('../renderer/js/theme-schedule.js');

//a local wall-clock time on a fixed day, so the tests do not depend on the machine's time zone
const at = (h, m = 0, day = 19) => new Date(2026, 11, day, h, m, 0, 0);

test('times are read as 24-hour HH:MM and anything else is refused', () => {
  assert.equal(TS.minutesOf('00:00'), 0);
  assert.equal(TS.minutesOf('07:30'), 450);
  assert.equal(TS.minutesOf('23:59'), 1439);
  for (const bad of ['24:00', '7:30', '07:60', '', null, undefined, '07:30:00', 'noon']) {
    assert.equal(TS.minutesOf(bad), null, String(bad));
    assert.equal(TS.valid(bad), false, String(bad));
  }
});

test('an ordinary day: day from its start up to (not including) night', () => {
  assert.equal(TS.isDay(at(6, 59), '07:00', '19:00'), false);
  assert.equal(TS.isDay(at(7, 0), '07:00', '19:00'), true);
  assert.equal(TS.isDay(at(12, 0), '07:00', '19:00'), true);
  assert.equal(TS.isDay(at(18, 59), '07:00', '19:00'), true);
  assert.equal(TS.isDay(at(19, 0), '07:00', '19:00'), false);
  assert.equal(TS.isDay(at(0, 0), '07:00', '19:00'), false);
  assert.equal(TS.isDay(at(23, 59), '07:00', '19:00'), false);
});

test('a day that crosses midnight (night shift): 22:00 to 06:00', () => {
  assert.equal(TS.isDay(at(21, 59), '22:00', '06:00'), false);
  assert.equal(TS.isDay(at(22, 0), '22:00', '06:00'), true);
  assert.equal(TS.isDay(at(23, 59), '22:00', '06:00'), true);
  assert.equal(TS.isDay(at(0, 0), '22:00', '06:00'), true);
  assert.equal(TS.isDay(at(5, 59), '22:00', '06:00'), true);
  assert.equal(TS.isDay(at(6, 0), '22:00', '06:00'), false);
  assert.equal(TS.isDay(at(12, 0), '22:00', '06:00'), false);
});

test('a night that starts at midnight, and a day that starts at midnight', () => {
  assert.equal(TS.isDay(at(23, 59), '08:00', '00:00'), true);
  assert.equal(TS.isDay(at(0, 0), '08:00', '00:00'), false);
  assert.equal(TS.isDay(at(0, 0), '00:00', '20:00'), true);
  assert.equal(TS.isDay(at(20, 0), '00:00', '20:00'), false);
});

test('equal or unreadable times mean always day, with no boundary to wait for', () => {
  assert.equal(TS.isDay(at(3), '09:00', '09:00'), true);
  assert.equal(TS.isDay(at(3), 'bad', '19:00'), true);
  assert.equal(TS.nextBoundary(at(3), '09:00', '09:00'), null);
  assert.equal(TS.delayUntilNext(at(3), '09:00', '09:00', 60000), 60000);
});

test('the next boundary is the soonest switch strictly after now, rolling into tomorrow', () => {
  assert.deepEqual(TS.nextBoundary(at(6, 0), '07:00', '19:00'), at(7, 0));
  assert.deepEqual(TS.nextBoundary(at(7, 0), '07:00', '19:00'), at(19, 0), 'exactly at a boundary looks to the next one');
  assert.deepEqual(TS.nextBoundary(at(20, 0), '07:00', '19:00'), at(7, 0, 20));
  //across midnight
  assert.deepEqual(TS.nextBoundary(at(23, 0), '22:00', '06:00'), at(6, 0, 20));
  assert.deepEqual(TS.nextBoundary(at(1, 0), '22:00', '06:00'), at(6, 0));
  assert.deepEqual(TS.nextBoundary(at(12, 0), '22:00', '06:00'), at(22, 0));
  //the last day of the month and of the year roll over too
  assert.deepEqual(TS.nextBoundary(new Date(2026, 11, 31, 23, 30), '07:00', '19:00'), new Date(2027, 0, 1, 7, 0));
});

test('the wait is just past the next boundary, but never longer than the cap (sleep, clock changes)', () => {
  assert.equal(TS.delayUntilNext(at(18, 59), '07:00', '19:00'), 60 * 1000 + 250);
  assert.equal(TS.delayUntilNext(at(8, 0), '07:00', '19:00', 15 * 60 * 1000), 15 * 60 * 1000);
});

test('the system source follows the light or dark appearance, whatever the time', () => {
  assert.equal(TS.period(at(3), {source: 'system', systemLight: true}), 'day');
  assert.equal(TS.period(at(13), {source: 'system', systemLight: false}), 'night');
  assert.equal(TS.period(at(13), {source: 'times', dayStart: '07:00', nightStart: '19:00'}), 'day');
  assert.equal(TS.period(at(2), {source: 'times', dayStart: '22:00', nightStart: '06:00'}), 'day');
});

//prefs.js with theme-schedule.js, a page that records classes and data attributes, and a clock that is set by hand
function loadPrefs(saved, startAt) {
  let now = startAt.getTime();
  const RealDate = Date;
  class FakeDate extends RealDate {
    constructor(...args) { if (args.length) super(...args); else super(now); }
    static now() { return now; }
  }
  const classes = new Set();
  const dataset = {};
  const timers = [];
  const winEvents = {};
  const docEvents = {};
  const storage = new Map([['fistbump.prefs', JSON.stringify(saved)]]);
  const sandbox = {
    Date: FakeDate,
    setTimeout: (fn, ms) => { timers.push({fn, ms}); return timers.length; },
    clearTimeout: () => {},
    window: {
      matchMedia: () => ({ matches: false }),
      addEventListener: (type, fn) => { winEvents[type] = fn; },
    },
    document: {
      hidden: false,
      documentElement: { classList: { toggle(name, on) { on ? classes.add(name) : classes.delete(name); } }, dataset },
      addEventListener: (type, fn) => { docEvents[type] = fn; },
    },
    localStorage: { getItem: k => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, String(v)) },
  };
  vm.createContext(sandbox);
  vm.runInContext(read('js/theme-schedule.js'), sandbox);
  vm.runInContext(read('js/prefs.js'), sandbox);
  return {
    Prefs: sandbox.window.Prefs, classes, dataset, timers, winEvents, docEvents,
    setNow: d => { now = d.getTime(); },
  };
}

test('a schedule picks the day or night theme (and Day or Night) at first paint', () => {
  const saved = {theme: 'retro', themeSchedule: 'times', dayTheme: 'matcha', nightTheme: 'dracula', dayStart: '07:00', nightStart: '19:00'};
  const day = loadPrefs(saved, at(9));
  assert.equal(day.dataset.theme, 'matcha');
  assert.equal(day.dataset.period, 'day');
  assert.ok(day.classes.has('day'));
  const night = loadPrefs(saved, at(23));
  assert.equal(night.dataset.theme, 'dracula');
  assert.equal(night.dataset.period, 'night');
  assert.ok(!night.classes.has('day'));
  //off, the manual theme and mode are used as before
  const off = loadPrefs({...saved, themeSchedule: 'off'}, at(9));
  assert.equal(off.dataset.theme, 'retro');
  assert.equal(off.dataset.period, undefined);
});

test('with Also switch Day and Night off, the schedule changes only the theme', () => {
  const p = loadPrefs({themeSchedule: 'times', dayTheme: 'matcha', nightTheme: 'dracula', scheduleAppearance: false, mode: 'night'}, at(9));
  assert.equal(p.dataset.theme, 'matcha');
  assert.ok(!p.classes.has('day'));
});

test('Darker stays Darker in the night part of a schedule, and gives way to Day by day', () => {
  const night = loadPrefs({themeSchedule: 'times', mode: 'darker'}, at(22));
  assert.ok(night.classes.has('darker'));
  const day = loadPrefs({themeSchedule: 'times', mode: 'darker'}, at(10));
  assert.ok(!day.classes.has('darker'));
  assert.ok(day.classes.has('day'));
});

test('the theme switches live at the boundary, after waking, and on focus', () => {
  const p = loadPrefs({themeSchedule: 'times', dayTheme: 'matcha', nightTheme: 'dracula', dayStart: '07:00', nightStart: '19:00'}, at(18, 59));
  const seen = [];
  p.Prefs.onChange((key, value, reason) => seen.push([key, value, reason]));
  assert.equal(p.dataset.theme, 'matcha');
  const timer = p.timers.at(-1);
  assert.equal(timer.ms, 60 * 1000 + 250, 'armed for just past 19:00');
  p.setNow(at(19, 0, 19));
  timer.fn();
  assert.equal(p.dataset.theme, 'dracula');
  assert.deepEqual(seen.at(-1), ['period', 'night', 'schedule']);
  //asleep through the morning boundary: the page comes back and looks at the clock
  p.setNow(at(8, 15, 20));
  p.docEvents.visibilitychange();
  assert.equal(p.dataset.theme, 'matcha');
  //the clock moved again while the window was in the background
  p.setNow(at(21, 0, 20));
  p.winEvents.focus();
  assert.equal(p.dataset.theme, 'dracula');
});

test('picking a theme by hand turns the schedule off and says why', () => {
  const p = loadPrefs({themeSchedule: 'times', dayTheme: 'matcha', nightTheme: 'dracula'}, at(9));
  const seen = [];
  p.Prefs.onChange((key, value, reason) => seen.push([key, value, reason]));
  p.Prefs.set('theme', 'cyber');
  assert.equal(p.Prefs.get('themeSchedule'), 'off');
  assert.equal(p.dataset.theme, 'cyber');
  assert.equal(p.dataset.period, undefined);
  assert.deepEqual(seen, [['theme', 'cyber', undefined], ['themeSchedule', 'off', 'manual-theme']]);
  //changing the day or night theme keeps the schedule on
  p.Prefs.set('themeSchedule', 'times');
  p.Prefs.set('dayTheme', 'arcade');
  assert.equal(p.Prefs.get('themeSchedule'), 'times');
  assert.equal(p.dataset.theme, 'arcade');
});

test('schedule preferences are validated like the others', () => {
  const p = loadPrefs({dayStart: '25:00', nightStart: 'late', themeSchedule: 'sometimes', dayTheme: 'nope'}, at(9));
  assert.equal(p.Prefs.get('dayStart'), '07:00');
  assert.equal(p.Prefs.get('nightStart'), '19:00');
  assert.equal(p.Prefs.get('themeSchedule'), 'off');
  assert.equal(p.Prefs.get('dayTheme'), 'classic');
  p.Prefs.set('dayStart', '6:00');
  assert.equal(p.Prefs.get('dayStart'), '07:00');
  p.Prefs.set('dayStart', '06:30');
  assert.equal(p.Prefs.get('dayStart'), '06:30');
  p.Prefs.set('nightTheme', 'auto-season');
  assert.equal(p.Prefs.get('nightTheme'), 'auto-season');
});
