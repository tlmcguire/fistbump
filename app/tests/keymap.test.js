const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

let store = {};
const window = {Prefs: {get: () => store, set: (_, v) => { store = v; }}};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js/keymap.js'), 'utf8'), {window});
const {Keymap} = window;
const press = (key, extra = {}) => ({key, metaKey: true, ...extra});

test('keymap: defaults match, and need Cmd or Ctrl without Alt', () => {
  assert.equal(Keymap.actionFor(press('p')), 'palette');
  assert.equal(Keymap.actionFor(press('1', {code: 'Digit1'})), 'nav-home');
  assert.equal(Keymap.actionFor({key: 'p'}), '');
  assert.equal(Keymap.actionFor(press('p', {altKey: true})), '');
});

test('keymap: rebinding takes effect, conflicts are refused, reset restores', () => {
  assert.notEqual(Keymap.set('search', 'mod+p'), '');
  assert.notEqual(Keymap.set('search', 'mod+c'), '');
  assert.equal(Keymap.set('search', 'mod+j'), '');
  assert.equal(Keymap.actionFor(press('j')), 'search');
  assert.equal(Keymap.actionFor(press('k')), '');
  Keymap.reset();
  assert.equal(Keymap.actionFor(press('k')), 'search');
});
