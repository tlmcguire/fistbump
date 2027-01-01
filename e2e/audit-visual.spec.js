const { test, expect } = require('./fixtures');

// Visual faults found auditing main before a release: the agenda squeezed into one grid column,
// buttons on paper drawn in the canvas's light ink, and a fit of 100% where the Job page says n/a.
async function seed(window) {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Product Designer', company_name: 'Northwind', raw_text: 'Design things.' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied', next_step_date: new Date().toLocaleDateString('en-CA') });
  });
  await window.reload({ waitUntil: 'domcontentloaded' });
}

test("today's agenda spans Home and its rows fit inside it", async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('home'));
  const card = window.locator('.home3-agenda');
  await expect(card).toBeVisible();
  const box = await card.boundingBox();
  const week = await window.locator('.home3-week').boundingBox();
  expect(Math.abs(box.width - week.width)).toBeLessThan(2);
  const row = await card.locator('.agenda-row').first().boundingBox();
  expect(row.y + row.height).toBeLessThanOrEqual(box.y + box.height);
});

test('a plain button on a paper card is readable', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => { location.hash = '#/tracker'; });
  const button = window.getByRole('button', { name: 'Preview import' });
  await expect(button).toBeVisible();
  const [ink, paper] = await button.evaluate(el => [getComputedStyle(el).color, getComputedStyle(el.closest('.paper')).color]);
  expect(ink).toBe(paper);
});

test('Home uses grammatically correct singular due copy', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('home'));
  const sub = window.locator('.home3-sub').first();
  await expect(sub).toContainText('1 thing needs you today');
  await expect(sub).not.toContainText('1 thing need you today');
});

test('a posting with no required skills reads n/a in the jobs list, as on its page', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => { location.hash = '#/list'; });
  await expect(window.locator('.jl3-fit[data-fit]').first()).toHaveText('n/a');
});
