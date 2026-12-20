const { test, expect } = require('./fixtures');

// Item 76: weekly application goal and streak. Opt-in: Home asks once, the goal lives in settings.

const today = () => new Date().toISOString().slice(0, 10);

const seedProfile = window => window.evaluate(() =>
  window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' }));

const apply = (window, n) => window.evaluate(async ({ n, day }) => {
  for (let i = 0; i < n; i++) {
    const job = await window.api.jobs.create({ source: 'manual', position_title: `Role ${i}`, company_name: `Co ${i}` });
    await window.api.applications.create({ job_id: job.id, status: 'Applied', date_applied: day });
  }
}, { n, day: today() });

test('goal is off by default; Home asks once and the prompt can be dismissed', async ({ window }) => {
  await seedProfile(window);
  await window.reload({ waitUntil: 'domcontentloaded' });
  await expect(window.locator('#home-goal-set')).toBeVisible();
  expect((await window.evaluate(() => window.api.applications.goal())).goal).toBe(0);
  await window.locator('#home-goal-dismiss').click();
  await expect(window.locator('.home3-goal')).toBeHidden();
  await window.reload({ waitUntil: 'domcontentloaded' });
  await window.locator('.home3-grid').waitFor();
  await expect(window.locator('.home3-goal')).toBeHidden();
});

test('setting a goal shows progress, a bar and Pico on hitting it; settings can turn it off', async ({ window }) => {
  await seedProfile(window);
  await apply(window, 2);
  await window.reload({ waitUntil: 'domcontentloaded' });
  await window.locator('#home-goal-input').fill('3');
  await window.locator('#home-goal-set').click();
  await expect(window.locator('#home-goal-count')).toHaveText('2 of 3 this week');
  await expect(window.locator('.home3-goal-bar')).toHaveAttribute('aria-valuenow', '2');
  await expect(window.locator('#home-goal-line')).toHaveCount(0);

  await apply(window, 1);
  await window.reload({ waitUntil: 'domcontentloaded' });
  await expect(window.locator('#home-goal-count')).toHaveText('3 of 3 this week');
  await expect(window.locator('#home-goal-line')).toBeVisible();

  // The heatmap: one square per day through today, today's square shaded for 3 applications.
  const todayCell = window.locator(`.home3-heat-cell[data-date="${today()}"]`);
  await expect(todayCell).toHaveAttribute('data-count', '3');
  await expect(todayCell).toHaveClass(/lv3/);
  await expect(todayCell).toHaveAttribute('title', /^3 applications on /);
  const cells = await window.locator('#home-heatmap .home3-heat-cell').count();
  expect(cells).toBeGreaterThanOrEqual(25 * 7 + 1);
  expect(cells).toBeLessThanOrEqual(26 * 7);
  await expect(window.locator('#home-heatmap')).toHaveAttribute('aria-label', '3 applications in the last 26 weeks');
  await window.locator('.home3-heat-table summary').click();
  await expect(window.locator('.home3-heat-table tbody tr')).toHaveCount(1);

  const goal = await window.evaluate(() => window.api.applications.goal());
  expect(goal).toMatchObject({ goal: 3, applied: 3, met: true, streak: 1 });
  expect(goal.days.at(-1)).toMatchObject({ date: today(), count: 3, level: 3 });

  await window.evaluate(() => window.api.settings.put({ 'goal.weekly_applications': 0 }));
  await window.reload({ waitUntil: 'domcontentloaded' });
  await window.locator('.home3-grid').waitFor();
  await expect(window.locator('#home-goal-count')).toHaveCount(0);
});

test('the Settings control saves and clears the goal', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('search', 'pref-weekly-goal'));
  const on = window.locator('#pref-weekly-goal-on');
  const input = window.locator('#pref-weekly-goal');
  await expect(on).not.toBeChecked();
  await on.check();
  await expect(input).toHaveValue('5');
  await input.fill('7');
  await input.press('Tab');
  await expect.poll(() => window.evaluate(() => window.api.settings.get().then(s => s['goal.weekly_applications']))).toBe(7);
  await on.uncheck();
  await expect.poll(() => window.evaluate(() => window.api.settings.get().then(s => s['goal.weekly_applications']))).toBe(0);
  await expect(input).toBeDisabled();
});
