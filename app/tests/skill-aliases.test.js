// Item 47: the skill-alias helpers keep the Settings map clean and within limits before it ever
// reaches the backend. The module is a plain script, so it is loaded into a bare context.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const renderer = path.join(__dirname, '..', 'renderer');
const load = () => {
  const sandbox = {window: {}};
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(renderer, 'js', 'skill-aliases.js'), 'utf8'), sandbox);
  return sandbox.window.SkillAliases;
};

test('normalize trims both sides and drops blank pairs', () => {
  const {normalize} = load();
  const out = normalize({'  our cms  ': '  Contentful  ', '': 'x', 'y': '   ', ok: 'pair'});
  assert.deepEqual(out, {'our cms': 'Contentful', ok: 'pair'});
});

test('add merges a valid pair and overwrites an existing alias', () => {
  const {add} = load();
  const first = add({}, 'our CMS', 'Contentful');
  assert.equal(first.error, undefined);
  assert.deepEqual(first.map, {'our CMS': 'Contentful'});

  // the same alias again replaces the skill rather than duplicating it
  const second = add(first.map, 'our CMS', 'Drupal');
  assert.equal(second.error, undefined);
  assert.deepEqual(second.map, {'our CMS': 'Drupal'});
});

test('add trims the pair it stores', () => {
  const {add} = load();
  const {map, error} = add({}, '  our cms  ', '  Contentful  ');
  assert.equal(error, undefined);
  assert.deepEqual(map, {'our cms': 'Contentful'});
});

test('add refuses blank, over-long and overflowing entries', () => {
  const {add, MAX_LEN, MAX_ALIASES} = load();
  assert.ok(add({}, '', 'skill').error, 'blank alias is refused');
  assert.ok(add({}, 'alias', '').error, 'blank skill is refused');
  assert.ok(add({}, 'a'.repeat(MAX_LEN + 1), 'skill').error, 'over-long alias is refused');
  assert.ok(add({}, 'alias', 's'.repeat(MAX_LEN + 1)).error, 'over-long skill is refused');

  // the cap counts distinct aliases; filling to the limit refuses one more
  const full = {};
  for (let i = 0; i < MAX_ALIASES; i++) full[`a${i}`] = 'skill';
  assert.ok(add(full, 'overflow', 'skill').error, 'the 201st alias is refused');
  // overwriting an existing alias is still allowed at the cap
  assert.equal(add(full, 'a0', 'other').error, undefined);
});

test('remove drops the alias and leaves the rest alone', () => {
  const {remove} = load();
  const map = {'our cms': 'Contentful', js: 'javascript'};
  assert.deepEqual(remove(map, 'our cms'), {js: 'javascript'});
  assert.deepEqual(remove(map, '  our cms  '), {js: 'javascript'}, 'removal trims too');
  assert.deepEqual(remove(map, 'missing'), map, 'removing an absent alias changes nothing');
});

test('the helpers never mutate the map they are given', () => {
  const {add, remove} = load();
  const map = {'a': 'b'};
  add(map, 'c', 'd');
  remove(map, 'a');
  assert.deepEqual(map, {a: 'b'}, 'the input map is untouched');
});