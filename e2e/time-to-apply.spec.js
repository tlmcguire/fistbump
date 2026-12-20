const { test, expect } = require('./fixtures');

// Item 79: the Tracker's "By speed to apply" block. The bucket math is covered by the Go tests
// (a job saved now cannot be seeded with an older posting date), so the stats response is stubbed
// here with known by_speed data and the renderer's insight rules are what is under test.

const week = new Date().toISOString().slice(0, 10);

const open = async (window, bySpeed, excluded = 0) => {
  await window.evaluate(async ({ bySpeed, excluded, week }) => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied', date_applied: week });
    const real = window.api.applications.stats;
    window.api.applications.stats = async (...a) => ({
      ...(await real(...a)), by_speed: bySpeed, speed_basis: { first_seen: 0, job_saved: 0, excluded },
    });
    window.App.go('tracker');
  }, { bySpeed, excluded, week });
  await window.waitForSelector('tr[data-id]');
  const block = window.locator('.tr3-chart-block', { hasText: 'By speed to apply' });
  await block.waitFor();
  return block;
};

test('insight appears with 10+ applications and a clear leader', async ({ window }) => {
  const block = await open(window, [
    { bucket: '1-3', applications: 6, responded: 4, response_rate: 0.667 },
    { bucket: '15+', applications: 6, responded: 0, response_rate: 0 },
  ], 2);
  await expect(block.locator('.tr3-role-name', { hasText: '1 to 3 days' })).toBeVisible();
  await expect(block.locator('.tr3-role-name', { hasText: '15 or more days' })).toBeVisible();
  await expect(block.locator('.tr3-speed-insight')).toContainText('within 1 to 3 days of the posting');
  await expect(block).toContainText('2 applications left out');

  const table = window.locator('details.tr3-chart-table');
  await table.locator('summary').click();
  await expect(table.locator('table.tr3-speed-table')).toContainText('15 or more days');
});

test('small samples get a note instead of an insight', async ({ window }) => {
  const block = await open(window, [
    { bucket: '1-3', applications: 2, responded: 2, response_rate: 1 },
    { bucket: '8-14', applications: 2, responded: 0, response_rate: 0 },
  ]);
  await expect(block.locator('.tr3-speed-insight')).toContainText('Too few applications');
});

test('no clear leader says so', async ({ window }) => {
  const block = await open(window, [
    { bucket: '1-3', applications: 6, responded: 2, response_rate: 0.333 },
    { bucket: '4-7', applications: 6, responded: 2, response_rate: 0.333 },
  ]);
  await expect(block.locator('.tr3-speed-insight')).toContainText('No timing stands out');
});
