const { test, expect } = require('./fixtures');

// Items 126, 130 and 132: the screens for the batch queue, search tracks and resume layouts.
test('queued fit checks run at once and wait for review', async ({ window }) => {
  const items = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Sam Doe', email: 'sam@example.com' });
    const a = await window.api.jobs.create({ source: 'manual', position_title: 'First', company_name: 'Co', raw_text: 'Python required' });
    const b = await window.api.jobs.create({ source: 'manual', position_title: 'Second', company_name: 'Co', raw_text: 'Go required' });
    await window.api.batchQueue.create({ job_ids: [a.id, b.id], kind: 'fit' });
    return window.api.batchQueue.list();
  });
  expect(items.map(i => [i.position_title, i.status, i.decision])).toEqual([['First', 'done', ''], ['Second', 'done', '']]);
  expect(JSON.parse(items[0].result).error).toBeUndefined();
});

test('a saved search can be moved into a track and the list follows it', async ({ window }) => {
  await window.evaluate(async () => {
    for (const name of ['Backend search', 'Design search']) await window.api.savedSearches.create({ name, query: { keywords: name } });
  });
  await window.reload({ waitUntil: 'domcontentloaded' });
  await window.locator('#nav-search').click();
  await window.getByLabel('New track name').fill('Design');
  await window.getByRole('button', { name: 'Add track' }).click();
  await expect(window.getByLabel('Search track')).toContainText('Design (0)');
  await window.getByLabel('Search track').selectOption('');
  await window.getByLabel('Track for "Design search"').selectOption({ label: 'Design' });
  await window.getByLabel('Search track').selectOption({ label: 'Design (1)' });
  await expect(window.locator('#saved-searches-list li')).toHaveCount(1);
});

test('a section order can be saved as a layout', async ({ window }) => {
  await window.evaluate(() => { location.hash = '#/resume'; });
  await window.getByLabel('Layout name').fill('Skills first');
  await window.getByRole('button', { name: 'Save order as layout' }).click();
  await expect(window.getByLabel('Saved layout')).toContainText('Skills first');
});
