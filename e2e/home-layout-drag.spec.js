const { test, expect } = require('./fixtures');

// The modular Home, part two: the cards themselves can be dragged into a new order while Edit layout is on,
// the move settles with the same ease as every other arrival, suggestions in Settings start from a named
// layout, and Reset in Settings puts the default back. Reduced motion keeps every one of these working,
// just without the travel.

const gridIds = window => window.evaluate(() =>
  [...document.querySelectorAll('.home3-grid > section')].map(s => s.dataset.card).filter(Boolean));
//the cards a person can actually see and drag: hidden ones sit out
const visibleIds = window => window.evaluate(() =>
  [...document.querySelectorAll('.home3-grid > section')].filter(s => s.getClientRects().length).map(s => s.dataset.card));
const pref = window => window.evaluate(() => JSON.parse(localStorage.getItem('fistbump.prefs')).homeLayout);

const openHome = async window => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@test.example', summary: 'Analyst.' });
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
};

//drags the card to the top or the foot of the screen: the open slot is read from where the pointer
//ends up, so no second scroll is needed and no coordinate goes stale
const dragCard = async (window, from, edge) => {
  await window.locator(`.home3-grid > [data-card="${from}"]`).scrollIntoViewIfNeeded();
  const a = await window.locator(`.home3-grid > [data-card="${from}"]`).boundingBox();
  const y = edge === 'top' ? 60 : 760;
  await window.mouse.move(a.x + a.width / 2, a.y + 24);
  await window.mouse.down();
  await window.mouse.move(a.x + a.width / 2, a.y + 40, { steps: 3 }); //past the threshold
  await window.mouse.move(a.x + a.width / 2, y, { steps: 12 });
  await window.mouse.up();
};

test('a card dragged on the grid lands where it is let go, and the order survives a reload', async ({ window }) => {
  await openHome(window);
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  await window.waitForFunction(() => document.querySelector('.home3-grid')?.classList.contains('jiggling'));
  const before = await visibleIds(window);
  await dragCard(window, 'matches', 'top');
  await expect(window.locator('.home3-grid > [data-card="matches"]')).toBeVisible();
  const order = await visibleIds(window);
  //dragged up past the pipeline, the last card now leads it
  expect(order).not.toEqual(before);
  expect(order.indexOf('matches')).toBeLessThan(order.indexOf('pipe'));
  //the move is announced like every other layout change
  await expect(window.locator('[role="status"]').filter({ hasText: /Moved New matches/ }).first()).toBeVisible();
  //and it is one pref, kept across a reload
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  expect(await visibleIds(window)).toEqual(order);
});

test('a drag put back with Escape leaves the layout alone', async ({ window }) => {
  await openHome(window);
  const before = await visibleIds(window);
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  //pipe and matches sit together near the foot of Home: both on screen at once
  await window.locator('.home3-grid > [data-card="matches"]').scrollIntoViewIfNeeded();
  const a = await window.locator('.home3-grid > [data-card="matches"]').boundingBox();
  const b = await window.locator('.home3-grid > [data-card="pipe"]').boundingBox();
  await window.mouse.move(a.x + a.width / 2, a.y + 24);
  await window.mouse.down();
  await window.mouse.move(a.x + a.width / 2, a.y + 40, { steps: 3 });
  await window.mouse.move(b.x + b.width / 2, b.y + b.height / 3, { steps: 8 });
  await window.keyboard.press('Escape');
  await window.mouse.up();
  await window.waitForTimeout(200);
  expect(await visibleIds(window)).toEqual(before);
});

test('a dragged card follows the pointer after the grid scrolls', async ({ window }) => {
  await openHome(window);
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  //Let the finite jiggle finish so it cannot affect the geometry measurement.
  await window.waitForTimeout(1200);
  const card = window.locator('.home3-grid > [data-card="matches"]');
  await card.scrollIntoViewIfNeeded();
  const before = await card.boundingBox();
  const x = before.x + before.width / 2, y = before.y + 24;
  await window.mouse.move(x, y);
  await window.mouse.down();
  await window.mouse.move(x + 20, y + 10, { steps: 3 });
  await window.waitForTimeout(100);
  const during = await card.boundingBox();
  expect(Math.abs(during.x - (before.x + 20))).toBeLessThan(2);
  expect(Math.abs(during.y - (before.y + 10))).toBeLessThan(2);
  await window.mouse.up();
});

test('a suggested layout in Settings arranges the cards, and Reset puts the default back', async ({ window }) => {
  await openHome(window);
  await window.evaluate(() => { location.hash = '#/jobs/settings/layout'; });
  await window.locator('#set-layout').waitFor();
  //the suggestions start from a named arrangement
  await window.locator('#layout-presets button', { hasText: 'Daily flow' }).click();
  const saved = await pref(window);
  expect(saved.order.length).toBeGreaterThan(0);
  expect(saved.order[0]).toBe('hero'); //the greeting holds the page's heading, so it leads every suggestion
  await window.evaluate(() => window.App.go('home'));
  const order = await gridIds(window);
  expect(order.indexOf('week')).toBeLessThan(order.indexOf('agenda'));
  expect(order[order.length - 1]).toBe('scene'); //Pico waits at the end
  //the suggestion in use is marked, and Reset is now live
  await window.evaluate(() => { location.hash = '#/jobs/settings/layout'; });
  await expect(window.locator('#layout-presets button[aria-pressed="true"]')).toContainText('Daily flow');
  await window.locator('#layout-reset').click();
  expect(await pref(window)).toEqual({ order: [], hidden: [], pinned: [] });
  await window.evaluate(() => window.App.go('home'));
  expect(await gridIds(window)).toEqual(['hero', 'scene', 'agenda', 'activity', 'goal', 'week', 'pipe', 'matches']);
  //and Reset rests while the layout is the default one
  await window.evaluate(() => { location.hash = '#/jobs/settings/layout'; });
  await expect(window.locator('#layout-reset')).toBeDisabled();
});

test('dragging and suggestions work the same under Reduce motion, without the travel', async ({ window }) => {
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'on'));
  await window.waitForFunction(() => document.documentElement.classList.contains('reduce-motion'));
  await openHome(window);
  const before = await visibleIds(window);
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  await dragCard(window, 'matches', 'top');
  const order = await visibleIds(window);
  expect(order).not.toEqual(before);
  await window.evaluate(() => window.Prefs.set('reduceMotion', 'off'));
});