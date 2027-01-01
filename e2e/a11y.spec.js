const { test, expect } = require('./fixtures');

// Keyboard-only pass: Tracker charts and the layout editor, plus Esc closing dialogs.

const seed = async window => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go, SQL' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied', date_applied: new Date().toISOString().slice(0, 10) });
  });
  await window.reload();
};

test('tracker charts: axis labels visible, table toggle keyboard-operable', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('tracker'));
  await expect(window.locator('.tr3-chart')).toHaveCount(2);
  await expect(window.locator('.tr3-axis').first()).toBeVisible();
  expect(await window.evaluate(() => [...document.querySelectorAll('.tr3-chart')].every(c => c.getAttribute('role') === 'img' && c.getAttribute('aria-label')))).toBe(true);
  const summary = window.locator('.tr3-chart-table summary').first();
  await summary.focus();
  await expect(summary).toBeFocused();
  await window.keyboard.press('Enter');
  await expect(window.locator('.tr3-chart-table').first()).toHaveAttribute('open', '');
  // Esc on a details element does not close it natively: Enter/Space toggles back.
  await window.keyboard.press('Enter');
  await expect(window.locator('.tr3-chart-table').first()).not.toHaveAttribute('open', '');
});

test('layout editor: cards are Tab-able while jiggling, Esc closes', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
  await window.locator('#home-jiggle-entry').evaluate(el => el.focus());
  await window.keyboard.press('Enter');
  await window.waitForFunction(() => document.querySelector('.home3-grid')?.classList.contains('jiggling'));
  //the grid is a tab stop while it shakes: the first card, then its badges
  await expect(window.locator('.home3-grid > [data-card="hero"]')).toBeFocused();
  await window.keyboard.press('Tab');
  await expect(window.locator('[data-card="hero"] .home3-badge.pin')).toBeFocused();
  await window.keyboard.press('Escape');
  await window.waitForFunction(() => !document.querySelector('.home3-grid')?.classList.contains('jiggling'));
});

test('tracker prep dialog closes with Esc', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('tracker'));
  await window.getByRole('button', { name: 'Prep' }).first().click();
  const dlg = window.locator('dialog[open]').last();
  await expect(dlg).toBeVisible();
  await window.keyboard.press('Escape');
  await expect(dlg).toHaveCount(0);
});
