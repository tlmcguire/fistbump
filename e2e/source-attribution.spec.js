const { test, expect } = require('./fixtures');

// Item 84: source attribution. The stats response carries by_source; the tracker charts card
// shows "Where your jobs come from" with bars and a table fallback.

const mondayOf = d => {
  const x = new Date(d);
  const wd = (x.getUTCDay() + 6) % 7;
  x.setUTCDate(x.getUTCDate() - wd);
  return x.toISOString().slice(0, 10);
};

test('where your jobs come from: groups by family, labels small samples, offers a table', async ({ window }) => {
  const monday = mondayOf(new Date());
  const stats = await window.evaluate(async ({ monday }) => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const a = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    await window.api.applications.create({ job_id: a.id, status: 'Interviewing', date_applied: monday });
    const b = await window.api.jobs.create({ source: 'manual', position_title: 'Data Analyst', company_name: 'Bloomberry' });
    await window.api.applications.create({ job_id: b.id, status: 'Applied', date_applied: monday });
    const c = await window.api.jobs.create({ source: 'manual', position_title: 'Platform Engineer', company_name: 'Cobalt' });
    await window.api.applications.create({ job_id: c.id, status: 'Offered', date_applied: monday });
    return window.api.applications.stats();
  }, { monday });

  expect(Array.isArray(stats.by_source)).toBe(true);
  expect(stats.by_source).toHaveLength(1);
  const fam = stats.by_source[0];
  expect(fam.source).toBe('pasted');
  expect(fam.jobs).toBe(3);
  expect(fam.applied).toBe(3);
  expect(fam.responded).toBe(2);
  expect(fam.offers).toBe(1);
  expect(fam.response_rate).toBeCloseTo(0.667, 3);
  expect(fam.small_sample).toBe(true);
  // A family name, never a board name.
  expect(JSON.stringify(stats.by_source)).not.toContain('board');

  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('tr[data-id]');
  const block = window.locator('.tr3-sources');
  await block.waitFor();
  await expect(block.locator('.tr3-chart-title')).toHaveText('Where your jobs come from');
  const row = block.locator('.tr3-source-row');
  await expect(row).toHaveCount(1);
  await expect(row).toContainText('Pasted or manual');
  await expect(row).toContainText('3 applied');
  await expect(row).toContainText('67% replied');
  await expect(row).toContainText('small sample');
  // Three applications are far from ten: no "leads" sentence.
  await expect(window.locator('.tr3-source-lead')).toHaveCount(0);

  const table = window.locator('details.tr3-source-details');
  await table.locator('summary').click();
  const cells = await table.locator('tbody tr td').allInnerTexts();
  expect(cells).toEqual(['Pasted or manual', '3', '–', '3', '2', '67%', '1']);
});
