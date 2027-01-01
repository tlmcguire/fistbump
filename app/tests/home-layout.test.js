// Unit tests for the Home layout (item 86): merging a saved layout with the cards this version has, the pure
// edits, and the pref's own validation.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');
const read = rel => fs.readFileSync(path.join(renderer, rel), 'utf8');

function loadLayout() {
  const sandbox = {window: {}};
  vm.runInNewContext(read('js/home-layout.js'), sandbox);
  return sandbox.window.HomeLayout;
}
const DEFAULT = ['hero', 'scene', 'activity', 'week', 'pipe', 'matches'];
const clone = v => JSON.parse(JSON.stringify(v));

test('an empty, missing or junk layout is the default order with nothing hidden', () => {
  const HL = loadLayout();
  for (const saved of [undefined, null, {}, {order: []}, 'order', 7, [], {order: 'hero', hidden: 3, pinned: {}}]) {
    assert.deepEqual(clone(HL.resolve(saved, DEFAULT)), {order: DEFAULT, hidden: [], pinned: []});
  }
});

test('unknown ids are ignored and duplicates are listed once', () => {
  const HL = loadLayout();
  const got = HL.resolve({order: ['week', 'ghost', 'week', 'hero', 42, ''], hidden: ['ghost', 'pipe', 'pipe'], pinned: ['nope']}, DEFAULT);
  assert.deepEqual(clone(got.order), ['week', 'pipe', 'matches', 'hero', 'scene', 'activity']);
  assert.deepEqual(clone(got.hidden), ['pipe']);
  assert.deepEqual(clone(got.pinned), []);
  assert.equal(new Set(got.order).size, got.order.length);
});

test('a card a newer version adds appears at its default position', () => {
  const HL = loadLayout();
  const saved = {order: ['matches', 'pipe', 'week', 'hero', 'scene']}; // saved before "activity" existed
  // activity follows scene by default, and scene is last in the saved order
  assert.deepEqual(clone(HL.resolve(saved, DEFAULT).order), ['matches', 'pipe', 'week', 'hero', 'scene', 'activity']);
  // a new first card goes first, a new last card after the one before it
  assert.deepEqual(clone(HL.resolve({order: ['b', 'c']}, ['a', 'b', 'c']).order), ['a', 'b', 'c']);
  assert.deepEqual(clone(HL.resolve({order: ['c', 'a']}, ['a', 'b', 'c']).order), ['c', 'a', 'b']);
});

test('a hidden card that disappears from the registry is dropped; a pinned one leads', () => {
  const HL = loadLayout();
  const got = HL.resolve({order: DEFAULT, hidden: ['matches', 'gone'], pinned: ['pipe']}, DEFAULT.filter(id => id !== 'matches'));
  assert.deepEqual(clone(got.hidden), []);
  assert.deepEqual(clone(got.order), ['pipe', 'hero', 'scene', 'activity', 'week']);
  assert.deepEqual(clone(got.pinned), ['pipe']);
});

test('the registry orders cards by "after" and lets a card register more than once', () => {
  const HL = loadLayout();
  for (const id of ['hero', 'scene', 'week', 'pipe']) HL.register({id, label: id});
  HL.register({id: 'goal', label: 'Goal', after: 'scene', build: () => null});
  HL.register({id: 'agenda', label: 'Agenda', after: 'scene'});
  HL.register({id: 'orphan', label: 'Orphan', after: 'missing'});
  HL.register({id: 'goal', label: 'Weekly goal'});
  HL.register({label: 'no id'});
  assert.deepEqual(clone(HL.list().map(c => c.id)), ['hero', 'scene', 'goal', 'agenda', 'week', 'pipe', 'orphan']);
  assert.equal(HL.get('goal').label, 'Weekly goal');
  assert.equal(typeof HL.get('goal').build, 'function');
  // a layout saved before those cards existed shows them at their default places
  assert.deepEqual(clone(HL.resolve({order: ['pipe', 'week', 'scene', 'hero']}).order), ['pipe', 'orphan', 'week', 'scene', 'goal', 'agenda', 'hero']);
});

test('moves stay inside the pinned block or below it, and clamp at the ends', () => {
  const HL = loadLayout();
  let l = HL.resolve({}, DEFAULT);
  assert.equal(HL.move(l, 'hero', -1), l);
  l = HL.move(l, 'hero', 1);
  assert.deepEqual(clone(l.order).slice(0, 2), ['scene', 'hero']);
  assert.equal(HL.move(l, 'matches', 1), l);
  l = HL.setPinned(l, 'pipe', true);
  assert.deepEqual(clone(l.order), ['pipe', 'scene', 'hero', 'activity', 'week', 'matches']);
  assert.equal(HL.move(l, 'scene', -1), l, 'a free card cannot move into the pinned block');
  assert.equal(HL.move(l, 'pipe', 1), l, 'a lone pinned card cannot leave the block');
  l = HL.setPinned(l, 'week', true);
  assert.deepEqual(clone(l.order).slice(0, 2), ['week', 'pipe']);
  assert.deepEqual(clone(HL.move(l, 'week', 1).order).slice(0, 2), ['pipe', 'week']);
  l = HL.setPinned(l, 'week', false);
  assert.deepEqual(clone(l.pinned), ['pipe']);
  assert.deepEqual(clone(l.order).slice(0, 3), ['pipe', 'week', 'scene']);
  assert.deepEqual(clone(HL.moveTo(HL.resolve({}, DEFAULT), 'matches', 0).order).slice(0, 2), ['matches', 'hero']);
});

test('hiding and restoring, and the stored pref is empty when the layout is the default', () => {
  const HL = loadLayout();
  let l = HL.resolve({}, DEFAULT);
  l = HL.setHidden(l, 'week', true);
  assert.deepEqual(clone(l.hidden), ['week']);
  assert.equal(HL.setHidden(l, 'week', true), l);
  assert.equal(HL.setHidden(l, 'ghost', true), l);
  assert.equal(HL.isDefault(l, DEFAULT), false);
  assert.deepEqual(clone(HL.toPref(l, DEFAULT)), {order: DEFAULT, hidden: ['week'], pinned: []});
  l = HL.setHidden(l, 'week', false);
  assert.deepEqual(clone(HL.toPref(l, DEFAULT)), {order: [], hidden: [], pinned: []});
  assert.deepEqual(clone(HL.toPref(HL.move(l, 'hero', 1), DEFAULT).order.slice(0, 2)), ['scene', 'hero']);
});

test('the pref keeps only a valid layout', () => {
  const store = {};
  const root = {classList: {toggle() {}}, dataset: {}};
  const sandbox = {
    window: {matchMedia: () => ({matches: false, addEventListener() {}})},
    localStorage: {getItem: k => store[k] ?? null, setItem: (k, v) => { store[k] = v; }},
    document: {documentElement: root, addEventListener() {}, querySelector: () => null},
    navigator: {platform: 'MacIntel', userAgent: 'Mac'},
    CSS: {}, Date, JSON, Object, Array, Set,
  };
  const load = saved => {
    if (saved !== undefined) store['fistbump.prefs'] = JSON.stringify(saved);
    vm.runInNewContext(read('js/prefs.js'), sandbox);
    return sandbox.window.Prefs;
  };
  let Prefs = load({homeLayout: {order: ['week', 'week', 3, 'hero'], hidden: 'x', pinned: ['pipe']}, theme: 'techno'});
  assert.deepEqual(clone(Prefs.get('homeLayout')), {order: ['week', 'hero'], hidden: [], pinned: ['pipe']});
  assert.equal(Prefs.get('theme'), 'techno');
  Prefs.set('homeLayout', 'junk');
  Prefs.set('homeLayout', [1, 2]);
  assert.deepEqual(clone(Prefs.get('homeLayout')), {order: ['week', 'hero'], hidden: [], pinned: ['pipe']});
  Prefs.set('homeLayout', {order: ['a'], hidden: ['b'], extra: 1});
  assert.deepEqual(clone(Prefs.get('homeLayout')), {order: ['a'], hidden: ['b'], pinned: []});
  assert.deepEqual(JSON.parse(store['fistbump.prefs']).homeLayout, {order: ['a'], hidden: ['b'], pinned: []});
  Prefs = load({homeLayout: 'nonsense'});
  assert.deepEqual(clone(Prefs.get('homeLayout')), {order: [], hidden: [], pinned: []});
});

test('suggested layouts arrange only the cards present, with the greeting leading', () => {
  const HL = loadLayout();
  const daily = HL.presetLayout('daily', DEFAULT);
  assert.equal(daily.order[0], 'hero');
  assert.equal(daily.order.length, DEFAULT.length);
  assert.deepEqual([...daily.order].sort(), [...DEFAULT].sort()); //every card exactly once
  assert.deepEqual(daily.pinned, []);
  //a card the suggestion names but this version lacks is dropped, and one it does not name keeps its place
  const partial = HL.presetLayout('focus', ['hero', 'week', 'scene']);
  assert.deepEqual(clone(partial.order), ['hero', 'week', 'scene']);
  assert.deepEqual(partial.hidden, []); //focus hides activity, which is not among them
  //the default suggestion is the default layout itself, and an unknown one does not crash
  assert.deepEqual(clone(HL.presetLayout('default', DEFAULT)), HL.resolve(null, DEFAULT));
  assert.deepEqual(clone(HL.presetLayout('nope', DEFAULT)), HL.resolve(null, DEFAULT));
});

test('card scales are bounded, persisted, and invalid values do not reset them', () => {
  const HL = loadLayout();
  let layout = HL.resolve({}, DEFAULT);
  assert.equal(HL.scaleOf(layout, 'week'), 1);
  layout = HL.setScale(layout, 'week', 1.25);
  assert.equal(HL.scaleOf(layout, 'week'), 1.25);
  assert.equal(HL.setScale(layout, 'week', 'not-a-scale'), layout);
  assert.equal(HL.setScale(layout, 'week', 2), layout);
  layout = HL.scaleBy(layout, 'week', -1);
  assert.equal(HL.scaleOf(layout, 'week'), 1.125);
  assert.deepEqual(clone(HL.toPref(layout, DEFAULT).scales), {week: 1.125});
  const resolved = HL.resolve({order: DEFAULT, scales: {week: 1.25, ghost: 0.75, pipe: 'bad'}}, DEFAULT);
  assert.deepEqual(clone(resolved.scales), {week: 1.25});
  assert.equal(HL.scaleOf(resolved, 'pipe'), 1);
  layout = HL.setScale(layout, 'week', 1);
  assert.deepEqual(clone(HL.toPref(layout, DEFAULT)), {order: [], hidden: [], pinned: []});
});

test('the preference cleaner keeps valid scales and optional widget ids', () => {
  const store = { 'fistbump.prefs': JSON.stringify({
    homeLayout: {order: ['week'], hidden: [], pinned: [], scales: {week: 1.25, pipe: 2, ghost: 'bad'}},
    homeWidgets: ['notes', 'notes', 4, 'quick-actions'],
  }) };
  const sandbox = {
    window: {matchMedia: () => ({matches: false, addEventListener() {}})},
    localStorage: {getItem: k => store[k] ?? null, setItem: (k, v) => { store[k] = v; }},
    document: {documentElement: {classList: {toggle() {}}, dataset: {}}, addEventListener() {}, querySelector: () => null},
    navigator: {platform: 'MacIntel', userAgent: 'Mac'}, CSS: {}, Date, JSON, Object, Array, Set,
  };
  vm.runInNewContext(read('js/prefs.js'), sandbox);
  assert.deepEqual(clone(sandbox.window.Prefs.get('homeLayout')), {order: ['week'], hidden: [], pinned: [], scales: {week: 1.25}});
  assert.deepEqual(clone(sandbox.window.Prefs.get('homeWidgets')), ['notes', 'quick-actions']);
});
