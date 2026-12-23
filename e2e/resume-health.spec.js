const { test, expect } = require('./fixtures');

// Item 53: the Resume view shows a 0-100 health score with a reason for every deduction.
test('resume health shows a score and a reason for each point lost', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', skills: ['go'] });
  });
  await window.evaluate(() => window.App.go('resume'));
  const panel = window.locator('.health');
  await expect(panel.locator('.health-score strong')).toBeVisible();
  const score = Number(await panel.locator('.health-score strong').textContent());
  const lost = (await panel.locator('.health-pts').allTextContents()).map(t => Number(t.replace(/\D/g, '')));
  expect(lost.length).toBeGreaterThan(0);
  expect(score).toBe(100 - lost.reduce((a, b) => a + b, 0));
  await expect(panel.locator('li[data-code="no_email"]')).toContainText('email');
});
