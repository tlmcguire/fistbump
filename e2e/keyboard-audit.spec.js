const { test, expect } = require('./fixtures');

// Item 98: arrow keys, Home/End and Escape layering in menus and the omnibox.
test('context menu moves with arrows, Home/End and Escape', async ({ window }) => {
  const appId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    return (await window.api.applications.create({ job_id: job.id })).id;
  });
  await window.evaluate(() => window.App.go('tracker'));
  await window.waitForSelector(`tr[data-id="${appId}"]`);
  await window.locator(`tr[data-id="${appId}"]`).first().dispatchEvent('contextmenu', { clientX: 100, clientY: 100 });
  const menu = window.locator('.ctx-menu');
  await expect(menu).toBeVisible();
  await window.keyboard.press('ArrowDown');
  await expect(menu.locator('[role^="menuitem"]:focus')).toHaveCount(1);
  const firstIndex = await window.evaluate(() =>
    [...document.querySelectorAll('.ctx-menu [role^="menuitem"]')].indexOf(document.activeElement));
  await window.keyboard.press('End');
  const lastIndex = await window.evaluate(() =>
    [...document.querySelectorAll('.ctx-menu [role^="menuitem"]')].indexOf(document.activeElement));
  expect(lastIndex).toBeGreaterThan(firstIndex);
  await window.keyboard.press('Home');
  expect(await window.evaluate(() =>
    [...document.querySelectorAll('.ctx-menu [role^="menuitem"]')].indexOf(document.activeElement))).toBe(0);
  await window.keyboard.press('Escape');
  await expect(menu).toBeHidden();
});

test('omnibox moves with arrows and Home/End', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    await window.api.jobs.create({ source: 'manual', position_title: 'Platform Engineer', company_name: 'Beta' });
  });
  await window.locator('#omnibox-input').fill('engineer');
  await window.waitForTimeout(300);
  await window.keyboard.press('ArrowDown');
  const first = await window.locator('#omnibox-input').getAttribute('aria-activedescendant');
  expect(first).not.toBe('omnibox-option-0');
  await window.keyboard.press('End');
  const last = await window.locator('#omnibox-input').getAttribute('aria-activedescendant');
  expect(last).not.toBe(first);
  await window.keyboard.press('Home');
  expect(await window.locator('#omnibox-input').getAttribute('aria-activedescendant')).toBe('omnibox-option-0');
});
