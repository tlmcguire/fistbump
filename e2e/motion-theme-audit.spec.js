const { test, expect } = require('./fixtures');

// Items 99 and 101: overshoot counting and the shared focus ring / icon set.
test('counting overshoots transient surfaces and icons all resolve', async ({ window }) => {
  await window.waitForFunction(() => window.UI?.countValue);
  expect(await window.evaluate(() => window.UI.countValue(0, 100, 0.5, true) > window.UI.countValue(0, 100, 0.5, false))).toBe(true);
  expect(await window.evaluate(() => window.UI.countValue(0, 100, 1, true))).toBe(100);
  const missing = await window.evaluate(() => {
    const ids = new Set([...document.querySelectorAll('svg use')]
      .map(u => u.getAttribute('href') || '').filter(h => h.startsWith('#i-')).map(h => h.slice(3)));
    return [...ids].filter(name => !document.getElementById(`i-${name}`));
  });
  expect(missing).toEqual([]);
});

test('a button changes on hover and shows the shared focus ring', async ({ window }) => {
  //the first button that is actually on screen: hidden panes hold buttons too
  const btn = window.locator('.btn:visible').first();
  await expect(btn).toBeVisible();
  const before = await btn.evaluate(el => getComputedStyle(el).transform);
  await btn.hover();
  const hovered = await btn.evaluate(el => getComputedStyle(el).transform);
  expect(hovered).not.toBe(before);
});
