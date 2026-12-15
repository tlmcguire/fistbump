const { test, expect } = require('./fixtures');

test('the model list marks one writing model as recommended and says why', async ({ window }) => {
  const models = await window.evaluate(() => window.api.models.list());
  const rec = models.filter((m) => m.recommended);
  expect(rec).toHaveLength(1);
  expect(rec[0].role || '').not.toBe('embedding');
  expect(rec[0].reason).toMatch(/GB of memory/);
  expect(rec[0].reason.toLowerCase()).not.toMatch(/fast|speed/);
  // advice only: nothing is chosen for the person
  expect(models.some((m) => m.selected && m.role !== 'embedding')).toBe(false);
});

test('Settings shows the badge and the reason on that row', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('ai'));
  const badge = window.locator('.model-badge');
  await expect(badge).toHaveCount(1);
  await expect(badge).toHaveText('Recommended for this computer');
  await expect(window.locator('.model-reason')).toContainText('GB of memory');
});
