const { test, expect } = require('./fixtures');

// Item 59: Settings shows where the space goes; a cache or index clears on its own, and records stay.
test('storage breakdown lists categories and clears a cache without touching jobs', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'manual', position_title: 'Keeper', company_name: 'Acme' });
  });
  await window.locator('#tab-settings').click();
  await window.getByRole('link', { name: 'Data and privacy' }).click();
  const rows = window.locator('#storage-breakdown li');
  await expect(rows.first()).toBeVisible();
  for (const id of ['models', 'embedding_cache', 'listing_index', 'search_cache', 'tailored_resumes', 'records']) {
    await expect(window.locator(`#storage-breakdown li[data-category="${id}"]`)).toHaveCount(1);
  }
  // your own data has no Clear button; the caches do
  await expect(window.locator('li[data-category="records"] .storage-clear')).toHaveCount(0);
  await expect(window.locator('li[data-category="tailored_resumes"] .storage-clear')).toHaveCount(0);
  await expect(window.locator('li[data-category="embedding_cache"] .storage-clear')).toHaveCount(1);

  const report = await window.evaluate(() => window.api.storage.report());
  expect(report.categories.length).toBe(6);
  const removed = await window.evaluate(() => window.api.storage.cleanup({ targets: ['embedding_cache', 'listing_index'] }));
  expect(removed.error).toBeUndefined();
  const jobs = await window.evaluate(() => window.api.jobs.list(''));
  expect(jobs.some(j => j.position_title === 'Keeper')).toBe(true);
});
