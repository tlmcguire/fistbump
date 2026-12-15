const { test, expect } = require('./fixtures');

test('stats count up once, then stay still when redrawn with the same value', async ({ window }) => {
  const out = await window.evaluate(async () => {
    const { stat } = window.UI;
    const n = document.createElement('b'); n.textContent = '40%';
    document.body.append(n);
    stat(n, 40, 'test:stat', '%');
    const mid = n.textContent;           // motion on: it starts below the value (or is already there if motion is off)
    await new Promise(r => setTimeout(r, 700));
    const done = n.textContent;
    stat(n, 40, 'test:stat', '%');       // same value: no count
    const again = n.textContent;
    stat(n, 55, 'test:stat', '%');       // changed: counts on from 40, never back through zero
    const first = parseInt(n.textContent, 10);
    await new Promise(r => setTimeout(r, 700));
    const end = n.textContent;
    n.remove();
    return { mid, done, again, first, end, motion: window.UI.motion() };
  });
  expect(out.done).toBe('40%');
  expect(out.again).toBe('40%');
  expect(out.end).toBe('55%');
  expect(out.first).toBeGreaterThanOrEqual(40);
  if (out.motion) expect(parseInt(out.mid, 10)).toBeLessThanOrEqual(40);
});

test('dialogs and menus settle with the shared overshoot curve', async ({ window }) => {
  const curve = await window.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--ease-overshoot').trim());
  expect(curve).toMatch(/^cubic-bezier\(/);
});
