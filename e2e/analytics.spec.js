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