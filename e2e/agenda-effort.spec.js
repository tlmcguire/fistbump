const { test, expect } = require('./fixtures');

// Item 58: every Home agenda item shows an effort hint, and sorting by effort reorders the list.
test('home agenda shows effort per item and sorts shortest first', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    // a saved job that has not been tailored: a long item (tailor, 45 min)
    await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    // an application whose next step is due: a short item
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Platform Lead', company_name: 'Bloom' });
    const app = await window.api.applications.create({ job_id: job.id, status: 'Applied' });
    await window.api.applications.update(app.id, { next_step_date: '2020-01-01' });
  });
  await window.evaluate(() => window.App.go('resume'));
  await window.evaluate(() => window.App.go('home'));
  const rows = window.locator('.agenda-row');
  await expect(rows.first()).toBeVisible();
  const kinds = await rows.evaluateAll(list => list.map(r => r.dataset.kind));
  expect(kinds.length).toBeGreaterThanOrEqual(2);
  for (const row of await rows.all()) await expect(row.locator('.agenda-effort')).toHaveText(/\d+ (min|h)|\d+ h \d+ min/);

  // urgent first: the due step leads; shortest first: minutes never go down the list
  await expect(rows.first()).toHaveAttribute('data-kind', 'due');
  await window.locator('.agenda-sort[data-sort="effort"]').click();
  const minutes = await window.locator('.agenda-effort').evaluateAll(list => list.map(n => Number(n.dataset.minutes)));
  expect(minutes).toEqual([...minutes].sort((a, b) => a - b));
  expect(minutes[minutes.length - 1]).toBe(45);
});
