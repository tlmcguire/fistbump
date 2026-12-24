const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..', 'renderer');
const window = {};
vm.runInNewContext(fs.readFileSync(path.join(root, 'js/keyboard.js'), 'utf8'),
  { window, document: { addEventListener() {} } });

test('keyboard: arrow step wraps both ways and handles empty lists', () => {
  assert.equal(window.Keyboard.step(0, 1, 3), 1);
  assert.equal(window.Keyboard.step(2, 1, 3), 0);
  assert.equal(window.Keyboard.step(0, -1, 3), 2);
  assert.equal(window.Keyboard.step(-1, 1, 3), 0);
  assert.equal(window.Keyboard.step(-1, -1, 3), 2);
  assert.equal(window.Keyboard.step(0, 1, 0), -1);
});

test('keyboard: Escape stack pops the topmost layer only', () => {
  const closed = [];
  window.Keyboard.stack.clear();
  window.Keyboard.stack.push(() => closed.push('menu'));
  window.Keyboard.stack.push(() => closed.push('dialog'));
  assert.equal(window.Keyboard.stack.size(), 2);
  window.Keyboard.stack.top().close();
  assert.deepEqual(closed, ['dialog']);
  window.Keyboard.stack.pop();
  assert.equal(window.Keyboard.stack.size(), 0);
});

test('motion: overshoot peaks above the target and settles on it', () => {
  // countValue lives in ui.js; load just the pure helper by extracting its body.
  const src = fs.readFileSync(path.join(root, 'js/ui.js'), 'utf8');
  const body = src.match(/const countValue = \([^)]*\) => \{[\s\S]*?\n  \};/)[0];
  const sandbox = {};
  vm.runInNewContext(body + '; sandbox.countValue = countValue;', { sandbox });
  assert.equal(sandbox.countValue(0, 100, 0), 0);
  assert.equal(sandbox.countValue(0, 100, 1), 100);
  assert.equal(sandbox.countValue(0, 100, 1, true), 100);
  assert.ok(sandbox.countValue(0, 100, 0.5, true) > sandbox.countValue(0, 100, 0.5, false));
});

test('theme audit: every focus-visible ring uses the shared width, High-Contrast is thicker', () => {
  const css = ['base.css', 'v3.css', 'views.css', 'finish.css', 'motion.css', 'tokens.css']
    .map(f => fs.readFileSync(path.join(root, 'styles', f), 'utf8')).join('\n');
  assert.ok(!/:focus-visible[^{]*\{[^}]*outline:\s*2px/.test(css), 'a 2px focus ring remains');
  const hc = css.match(/\.high-contrast :focus-visible \{[^}]+\}/);
  assert.ok(hc && /outline-width:\s*4px/.test(hc[0]), 'High-Contrast ring should be 4px');
});

test('theme audit: every icon used in JS exists in the sprite', () => {
  const html = fs.readFileSync(path.join(root, 'index.html'), 'utf8');
  const ids = new Set([...html.matchAll(/id="i-([a-z0-9-]+)"/g)].map(m => m[1]));
  const used = new Set();
  for (const dir of ['js', 'views']) {
    const walk = d => fs.readdirSync(d, { withFileTypes: true }).forEach(e => {
      const p = path.join(d, e.name);
      if (e.isDirectory()) walk(p);
      else if (e.name.endsWith('.js')) for (const m of fs.readFileSync(p, 'utf8').matchAll(/icon\("([a-z0-9-]+)"\)/g)) used.add(m[1]);
    });
    walk(path.join(root, dir));
  }
  assert.deepEqual([...used].filter(name => !ids.has(name)), []);
});

test('motion audit: queue arrival and transient surfaces use overshoot easing', () => {
  const motion = fs.readFileSync(path.join(root, 'styles/motion.css'), 'utf8');
  const v3 = fs.readFileSync(path.join(root, 'styles/v3.css'), 'utf8');
  assert.match(motion, /\.search-check-row\.arrived \{ animation: arrival-glow/);
  assert.match(v3, /\.menustrip-panel[^{]*\{[^}]*var\(--ease-overshoot\)/);
});
