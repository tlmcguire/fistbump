const { test, expect } = require('./fixtures');

test('the first paint has the bar, theme and motion settings in place: no layout shift at startup', async ({ window }) => {
  await window.addInitScript(() => {
    window.__shift = 0;
    new PerformanceObserver(l => { for (const e of l.getEntries()) if (!e.hadRecentInput) window.__shift += e.value; }).observe({ type: 'layout-shift', buffered: true });
  });
  await window.reload();
  await window.waitForTimeout(1200);
  expect(await window.evaluate(() => window.__shift)).toBeLessThan(0.02);
  // the bar's position preference is a class on <html> by the time the body exists
  expect(await window.evaluate(() => document.documentElement.classList.contains('bar-top'))).toBe(true);
});

test('toolbar keys are raised, then pushed in under a press', async ({ window }) => {
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  const key = window.locator('#search-form').getByRole('button', { name: 'Filters' });
  //the toolbar settles before a press reads its shadow
  await window.waitForTimeout(500);
  const rest = await key.evaluate(el => getComputedStyle(el).boxShadow);
  expect(rest).toContain('inset');
  const box = await key.boundingBox();
  await window.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await window.mouse.down();
  await window.waitForTimeout(200);
  const pressed = await key.evaluate(el => getComputedStyle(el).boxShadow);
  expect(pressed).not.toBe(rest);
  await window.mouse.up();
});

test('a board card rises on hover, and stays put with reduced motion', async ({ window }) => {
  await window.evaluate(async () => { await window.api.jobs.create({ source: 'pasted', position_title: 'Analyst', company_name: 'Acme', raw_text: 'Role\n\nRequirements:\n- SQL' }); });
  await window.reload();
  await window.evaluate(() => window.App.go('list'));
  //the board settles before a forced click on the segment radio can land
  await window.waitForTimeout(600);
  await window.getByRole('radio', { name: 'Board' }).check({ force: true });
  const card = window.locator('.jl3-card').first();
  await card.waitFor();
  await card.hover();
  await window.waitForTimeout(400);
  expect(await card.evaluate(el => getComputedStyle(el).transform)).not.toBe('none');
  await window.evaluate(() => document.documentElement.classList.add('reduce-motion'));
  await window.mouse.move(0, 0);
  await card.hover();
  await window.waitForTimeout(400);
  expect(await card.evaluate(el => getComputedStyle(el).transform)).toBe('none');
});
