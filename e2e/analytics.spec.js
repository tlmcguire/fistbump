const { test, expect } = require('./fixtures');

// Item 37: response-rate analytics. The stats endpoint returns weekly buckets and role groups;
// the tracker stats card renders them as inline SVG charts with a table fallback.

// Monday of the week containing d, as YYYY-MM-DD (matches the backend's weekStart).
const mondayOf = d => {
  const x = new Date(d);
  const wd = (x.getUTCDay() + 6) % 7;
  x.setUTCDate(x.getUTCDate() - wd);
  return x.toISOString().slice(0, 10);
};

test('weekly buckets and charts render with seeded data', async ({ window }) => {
  const thisMonday = mondayOf(new Date());
  const lastMonday = mondayOf(new Date(Date.now() - 7 * 86400000));

  await window.evaluate(async ({ thisMonday, lastMonday }) => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const eng = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    await window.api.applications.create({ job_id: eng.id, status: 'Interviewing', date_applied: thisMonday });
    const design = await window.api.jobs.create({ source: 'manual', position_title: 'UX Designer', company_name: 'Bloomberry' });
    await window.api.applications.create({ job_id: design.id, status: 'Saved', date_applied: lastMonday });
  }, { thisMonday, lastMonday });

  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('tr[data-id]');

  // The charts section appears once stats arrive: bars + rate line + role block.
  const charts = window.locator('section.tr3-charts');
  await charts.waitFor();
  await expect(charts).toBeVisible();
  await expect(window.locator('svg.tr3-chart')).toHaveCount(2);
  await expect(window.locator('.tr3-chart-title', { hasText: 'Applications per week' })).toBeVisible();
  await expect(window.locator('.tr3-role-name', { hasText: 'engineer' })).toBeVisible();
  await expect(window.locator('.tr3-role-name', { hasText: 'designer' })).toBeVisible();

  // The accessible table fallback carries the same numbers.
  const table = window.locator('details.tr3-chart-table');
  await expect(table).toBeVisible();
  await table.locator('summary').click();
  const text = await table.innerText();
  expect(text).toContain(thisMonday);
  expect(text).toContain(lastMonday);
  // One application applied this week and one last week.
  const rows = await table.locator('tbody tr').count();
  expect(rows).toBeGreaterThanOrEqual(2);

  // Tooltips carry exact numbers. SVG titles need textContent, not innerText.
  const titles = await window.evaluate(() =>
    [...document.querySelectorAll('svg.tr3-chart title')].map(t => t.textContent));
  expect(titles.some(t => t && t.includes('applied') && t.includes('responded'))).toBe(true);
});

test('charts stay hidden with no applied dates', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: 'Acme' });
    await window.api.applications.create({ job_id: job.id });
  });

  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('tr[data-id]');
  // The application has no date_applied, so the timeline is empty and the charts stay hidden.
  await window.waitForTimeout(600);
  await expect(window.locator('section.tr3-charts')).toBeHidden();
});
// Item 67: response rate per resume version, with each version named and a note while samples are small.
test('the tracker compares response rates by resume version', async ({ window }) => {
  await window.evaluate(async () => {
    const today = new Date().toISOString().slice(0, 10);
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const general = await window.api.resumes.create({ version_label: 'General', content: 'Ada Okafor\nAnalyst' });
    const data = await window.api.resumes.create({ version_label: 'Data focus', content: 'Ada Okafor\nData analyst' });
    const sends = [['A', general.id, 'Interviewing'], ['B', general.id, 'Applied'], ['C', data.id, 'Offered']];
    for (const [co, resume, status] of sends) {
      const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: co });
      await window.api.applications.create({ job_id: job.id, status, date_applied: today, base_resume_id: resume });
    }
  });
  const stats = await window.evaluate(() => window.api.applications.stats());
  expect(stats.by_resume.map(r => [r.label, r.applications, r.response_rate])).toEqual([['General', 2, 0.5], ['Data focus', 1, 1]]);

  await window.evaluate(() => { window.App.go('tracker'); });
  const block = window.locator('.tr3-chart-block', { has: window.locator('.tr3-chart-title', { hasText: 'By resume version' }) });
  await expect(block).toBeVisible();
  await expect(block.locator('.tr3-role-name')).toHaveText(['General', 'Data focus']);
  await expect(block).toContainText('fewer than 5 applications');
  const table = window.locator('details.tr3-chart-table');
  await table.locator('summary').click();
  await expect(table.locator('table').last()).toContainText('Data focus');
});
