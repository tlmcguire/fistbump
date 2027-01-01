const { test, expect } = require('./fixtures');

// Item 86, the iOS way: hold any card on Home for a moment and the whole grid shakes; drag to
// reorder, hide a card with its badge, click the background or press Escape to finish. The layout is
// one pref that survives a reload, and a keyboard person enters with the same control Tab finds.

const openHome = async window => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: '<PII type="EMAIL" id="201"/>', summary: 'Analyst.' });
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
};
const visibleIds = window => window.evaluate(() =>
  [...document.querySelectorAll('.home3-grid > section')].filter(s => s.getClientRects().length).map(s => s.dataset.card));
const jiggleOn = window => window.waitForFunction(() => document.querySelector('.home3-grid')?.classList.contains('jiggling'));
const jiggleOff = window => window.waitForFunction(() => !document.querySelector('.home3-grid')?.classList.contains('jiggling'));
const enter = async window => {
  //the entry control is visually hidden (a keyboard and screen-reader control), so it is entered by
  //focus and Enter rather than a pointer click
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
};

//hold a card for the length of a long-press, then let go
const holdCard = async (window, id) => {
  await window.locator(`.home3-grid > [data-card="${id}"]`).scrollIntoViewIfNeeded();
  const box = await window.locator(`.home3-grid > [data-card="${id}"]`).boundingBox();
  await window.mouse.move(box.x + box.width / 2, box.y + 24);
  await window.mouse.down();
  await window.waitForTimeout(650);
  await window.mouse.up();
};

test('a hold makes the grid jiggle, a drag reorders it, and clicking away finishes', async ({ window }) => {
  await openHome(window);
  const before = await visibleIds(window);
  await holdCard(window, 'matches');
  await jiggleOn(window);
  await expect(window.locator('.home3-jiggle-done')).toBeVisible();
  await expect(window.locator('[role="status"]').filter({ hasText: /Rearranging Home/ }).first()).toBeVisible();
  //drag with the grid jiggling reorders it, and says where the card landed
  await window.locator('.home3-grid > [data-card="matches"]').scrollIntoViewIfNeeded();
  const a = await window.locator('.home3-grid > [data-card="matches"]').boundingBox();
  await window.mouse.move(a.x + a.width / 2, a.y + 24);
  await window.mouse.down();
  await window.mouse.move(a.x + a.width / 2, 80, { steps: 10 });
  await window.mouse.up();
  const order = await visibleIds(window);
  expect(order).not.toEqual(before);
  expect(order.indexOf('matches')).toBeLessThan(order.indexOf('pipe'));
  await expect(window.locator('[role="status"]').filter({ hasText: /Moved New matches/ }).first()).toBeVisible();
  //clicking the background ends the shake
  await window.mouse.click(10, 700);
  await jiggleOff(window);
  await expect(window.locator('.home3-jiggle-done')).toBeHidden();
  //and the layout is one pref, kept across a reload
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  expect(await visibleIds(window)).toEqual(order);
});

test('the Done pill and Escape end the shake; Alt+arrow moves the focused card', async ({ window }) => {
  await openHome(window);
  await enter(window);
  await jiggleOn(window);
  //the keyboard enters the grid: the first card holds the focus
  await expect(window.locator('.home3-grid > [data-card="hero"]')).toBeFocused();
  await window.keyboard.press('Alt+ArrowDown');
  await expect(window.locator('[role="status"]').filter({ hasText: /Moved/ }).first()).toBeVisible();
  const order = await visibleIds(window);
  expect(order.indexOf('hero')).toBeGreaterThan(order.indexOf('scene'));
  await window.keyboard.press('Escape');
  await jiggleOff(window);
  await enter(window);
  await jiggleOn(window);
  await window.locator('.home3-jiggle-done').click();
  await jiggleOff(window);
});

test('a hidden card leaves Home and comes back from Settings', async ({ window }) => {
  await openHome(window);
  await enter(window);
  await jiggleOn(window);
  //the greeting holds the page's heading, so it carries no hide badge
  await expect(window.locator('.home3-grid > [data-card="hero"] .home3-badge.hide')).toHaveCount(0);
  await window.locator('.home3-grid > [data-card="pipe"] .home3-badge.hide').click();
  await expect(window.locator('.home3-grid > [data-card="pipe"]')).toHaveCount(0);
  await expect(window.locator('[role="status"]').filter({ hasText: /Hid Your jobs/ }).first()).toBeVisible();
  await window.evaluate(() => { location.hash = '#/jobs/settings/layout'; });
  await window.locator('#layout-hidden button', { hasText: 'Your jobs' }).click();
  await window.evaluate(() => window.App.go('home'));
  await expect(window.locator('.home3-grid > [data-card="pipe"]')).toBeVisible();
  await expect(window.locator('#layout-hidden')).toBeHidden();
});