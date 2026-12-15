const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function load() {
  const style = new Map();
  const store = new Map();
  const events = [];
  const win = {
    document: { documentElement: { style: { setProperty: (k, v) => style.set(k, v), removeProperty: (k) => style.delete(k) } } },
    localStorage: { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) },
    dispatchEvent: (e) => events.push(e.detail.kind),
  };
  win.window = win;
  const ctx = vm.createContext({ ...win, CustomEvent: class { constructor(t, o) { this.detail = o.detail; } } });
  ctx.window = ctx;
  vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'renderer', 'js', 'extensions.js'), 'utf8'), ctx);
  return { F: ctx.Fistbump, style, store, events };
}

test('tokens: only custom properties with plain values are applied, and they persist', () => {
  const { F, style, store } = load();
  const applied = F.tokens.set({ '--mark': '#7bd', 'color': 'red', '--evil': 'url(http://x)', '--rule': 'red; background: blue', '--ok-2': '12px' });
  assert.deepEqual(applied.sort(), ['--mark', '--ok-2']);
  assert.equal(style.get('--mark'), '#7bd');
  assert.ok(!style.has('color') && !style.has('--evil') && !style.has('--rule'));
  assert.ok(store.get('fistbump.tokens').includes('--mark'));
  F.tokens.reset();
  assert.equal(style.size, 0);
  assert.equal(store.has('fistbump.tokens'), false);
});

test('commands, menus and context items can be added and removed', () => {
  const { F, events } = load();
  const off = F.commands.add({ id: 'x', label: 'X', go() {} });
  assert.equal(F.commands.all().length, 1);
  off();
  assert.equal(F.commands.all().length, 0);
  const rm = F.menu.add('help', { id: 'h', label: 'H', run() {} });
  assert.equal(F.menu.items('help').length, 1);
  assert.equal(F.menu.items('file').length, 0);
  rm();
  assert.equal(F.menu.items('help').length, 0);
  F.contextMenu.add({ id: 'c', label: 'C', when: (t) => t === 'row', run() {} });
  assert.equal(F.contextMenu.forTarget('row').length, 1);
  assert.equal(F.contextMenu.forTarget('other').length, 0);
  assert.throws(() => F.commands.add({ label: 'no id' }), { name: 'TypeError' });
  assert.ok(events.includes('commands') && events.includes('menu'));
});
