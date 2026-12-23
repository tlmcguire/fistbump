const { test, expect } = require('./fixtures');

// Item 60: the restore drill passes a good export, fails a broken one with a reason, and never changes live data.
test('backup drill passes a good export, fails a damaged one, and leaves data alone', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    await window.api.jobs.create({ source: 'manual', position_title: 'Designer', company_name: 'Bloom' });
  });
  const jobsBefore = await window.evaluate(async () => (await window.api.jobs.list('')).length);

  await window.locator('#tab-settings').click();
  await window.getByRole('link', { name: 'Data and privacy' }).click();
  await window.locator('#drill-live-btn').click();
  const box = window.locator('#drill-result');
  await expect(box).toContainText('Passed');
  await expect(box).toHaveAttribute('data-ok', 'true');
  await expect(box.locator('li[data-table="jobs"]')).toContainText('2 in the file, 2 restored');

  // a damaged file (cut short): failed, with the reason
  const damaged = await window.evaluate(async () => {
    const doc = JSON.stringify(await window.api.storage.exportFull());
    const res = await window.api.storage.backupDrill({ document_text: doc.slice(0, Math.floor(doc.length / 2)) });
    return res;
  });
  expect(damaged.ok).toBe(false);
  expect(damaged.problems.join(' ')).toMatch(/not a valid Fistbump export/);

  // a good file by document: round-trips with matching counts
  const good = await window.evaluate(async () => window.api.storage.backupDrill({ document: await window.api.storage.exportFull() }));
  expect(good.ok).toBe(true);
  expect(good.tables.jobs).toMatchObject({ expected: 2, restored: 2, ok: true });

  const jobsAfter = await window.evaluate(async () => (await window.api.jobs.list('')).length);
  expect(jobsAfter).toBe(jobsBefore);
});
