const { test, expect } = require('./fixtures');

// Item 85: the application journey. The endpoint orders the saved/applied/interview steps with the days
// between them; the Tracker history row draws them as an SVG timeline with a list fallback and exports.

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: 'Acme' });
  const app = await window.api.applications.create({ job_id: job.id });
  await window.api.applications.update(app.id, { status: 'Applied', date_applied: '2026-12-01' });
  await window.api.applications.update(app.id, { notes: 'Referral from Sam' });
  await window.api.applications.update(app.id, { status: 'Interviewing' });
  return app.id;
});

test('the journey endpoint returns ordered steps and totals', async ({ window }) => {
  const id = await seed(window);
  const j = await window.evaluate(id => window.api.applications.journey(id), id);
  expect(j.steps.map(s => s.kind)).toEqual(['saved', 'applied', 'note', 'interviewing']);
  expect(j.steps[0].gap_days).toBe(0);
  for (const s of j.steps) expect(s.gap_days).toBeGreaterThanOrEqual(0);
  expect(j.totals.days_to_first_response).not.toBeNull();
  expect(j.company_name).toBe('Acme');
  const missing = await window.evaluate(() => window.api.applications.journey(999999));
  expect(missing.error.code).toBe('not_found');
});

test('the tracker draws the journey with tooltips, a list view and exports', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('tracker'));
  await window.waitForSelector('tr[data-id]');
  await window.locator('tr[data-id] button[title="Show the activity history"]').first().click();

  const card = window.locator('.jr-card');
  await expect(card).toBeVisible();
  await expect(card.locator('svg.jr-svg')).toBeVisible();
  await expect(card.locator('.jr-node')).toHaveCount(4);
  await expect(card.locator('.jr-node.jr-stage')).toHaveCount(3);
  await expect(card.locator('.jr-node').first()).toHaveAttribute('data-tip', /Saved/);

  // the list fallback holds the same steps
  await card.getByRole('button', { name: 'View as list' }).click();
  const list = card.getByRole('list', { name: 'Application journey steps' });
  await expect(list).toBeVisible();
  await expect(list.locator('li')).toHaveCount(4);
  await expect(card.locator('svg.jr-svg')).toBeHidden();
  await expect(list).toContainText('Referral from Sam');
  await card.getByRole('button', { name: 'View as timeline' }).click();
  await expect(card.locator('svg.jr-svg')).toBeVisible();

  // exports are generated locally from the response
  const text = await window.evaluate(async () => {
    const id = Number(document.querySelector('tr[data-id]').dataset.id);
    const j = await window.api.applications.journey(id);
    return { text: window.Journey.asText(j), md: window.Journey.asMarkdown(j), csv: window.Journey.asCSV(j) };
  });
  expect(text.text).toContain('Journey: Analyst at Acme');
  expect(text.text).toContain('Applied');
  expect(text.md).toContain('| Date | Step |');
  expect(text.csv.split('\r\n')[0]).toBe('"Company","Position","Date","Step","Days since previous step","Detail"');
  expect(text.csv).toContain('"Acme","Analyst"');

  const [download] = await Promise.all([
    window.waitForEvent('download'),
    card.getByRole('button', { name: 'Download Markdown' }).click(),
  ]);
  expect(download.suggestedFilename()).toBe('Fistbump-Journey-Acme.md');
});

test('on a narrow window the list replaces the horizontal timeline', async ({ window }) => {
  await seed(window);
  await window.setViewportSize({ width: 600, height: 800 });
  await window.evaluate(() => window.App.go('tracker'));
  await window.waitForSelector('tr[data-id]');
  await window.locator('tr[data-id] button[title="Show the activity history"]').first().click();
  await expect(window.locator('.jr-card .jr-list')).toBeVisible();
  await expect(window.locator('.jr-card svg.jr-svg')).toBeHidden();
});
