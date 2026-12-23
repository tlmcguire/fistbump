const { test, expect } = require('./fixtures');

// Item 83: compare two or three saved jobs side by side, from the Jobs list's multi-select and
// from "Compare with…" on the Job page. Facts come from POST /v1/jobs/compare (no model).

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.', skills: ['SQL'] });
  const make = (title, company, extra) => window.api.jobs.create({
    source: 'pasted', position_title: title, company_name: company, location: 'Boston, MA', ...extra,
  });
  const a = await make('Data Analyst', 'Tidewater Logistics', { work_mode: 'Hybrid', pay_min: 90000, pay_max: 110000,
    raw_text: 'Data Analyst\nTidewater Logistics\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes' });
  const b = await make('Data Analyst', 'Bloomberry', { work_mode: 'Remote', pay_min: 130000, pay_max: 150000,
    raw_text: 'Data Analyst\nBloomberry\n\nRequirements:\n- Experience with SQL' });
  const c = await make('Data Analyst', 'Cobalt Freight', { work_mode: 'Hybrid',
    raw_text: 'Data Analyst\nCobalt Freight\n\nRequirements:\n- Experience with SQL' });
  await window.api.applications.create({ job_id: a.id, status: 'Applied' });
  return [a.id, b.id, c.id];
});

test('select two jobs in the Jobs list and compare them in an accessible table', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('list'));
  const rows = window.locator('.jl3-row');
  await expect(rows).toHaveCount(3);
  await rows.filter({ hasText: 'Tidewater' }).locator('input.jl3-check').check();
  await expect(window.locator('.jl3-compare')).toBeDisabled();
  await rows.filter({ hasText: 'Bloomberry' }).locator('input.jl3-check').check();
  await window.locator('.jl3-compare').click();

  const dialog = window.locator('dialog.jc-dialog');
  const table = dialog.locator('table.jc-table');
  await expect(table).toBeVisible();
  await expect(table.locator('thead th[scope="col"]')).toHaveCount(3); // the row-header column plus two jobs
  await expect(table.locator('tbody th[scope="row"]', { hasText: 'Pay' }).first()).toBeVisible();

  // Pay: $130k-$150k beats $90k-$110k; the row marks it Better without naming a winner.
  const payRow = table.locator('tr[data-row="pay"]');
  await expect(payRow.locator('.jc-better')).toHaveCount(1);
  await expect(payRow.locator('td.jc-best')).toContainText('$130k');
  await expect(dialog).not.toContainText(/winner:/i);
  await expect(table.locator('tr[data-row="fit"]')).toContainText('%');
  await expect(table.locator('tr[data-row="missing"]')).toContainText(/kubernetes/i);

  // Differences only hides the rows where both jobs match (title is the same for both).
  await expect(table.locator('tr[data-row="title"]')).toHaveCount(1);
  await dialog.getByLabel('Show differences only').check();
  await expect(table.locator('tr[data-row="title"]')).toHaveCount(0);
  await expect(table.locator('tr[data-row="company"]')).toHaveCount(1);

  await dialog.getByRole('button', { name: 'Close' }).click();
  await expect(dialog).toHaveCount(0);
});

test('three selected jobs compare in three columns', async ({ window }) => {
  const ids = await seed(window);
  await window.evaluate(() => window.App.go('list'));
  const rows = window.locator('.jl3-row');
  await expect(rows).toHaveCount(3);
  for (let i = 0; i < 3; i++) await rows.nth(i).locator('input.jl3-check').check();
  await expect(window.locator('.jl3-compare')).toBeEnabled();
  await window.locator('.jl3-compare').click();
  await expect(window.locator('table.jc-table thead th[scope="col"]')).toHaveCount(4);
  expect(ids).toHaveLength(3);
});

test('Compare with… on the Job page picks another saved job', async ({ window }) => {
  const [a] = await seed(window);
  await window.evaluate(id => window.JobPage.open(id), a);
  await window.locator('.job3-more summary').click();
  await window.getByRole('button', { name: 'Compare with…' }).click();
  const pick = window.locator('dialog.jc-pick');
  await expect(pick.locator('input[type="checkbox"]')).toHaveCount(2);
  await expect(pick.getByRole('button', { name: 'Compare' })).toBeDisabled();
  await pick.locator('input[type="checkbox"]').first().check();
  await pick.getByRole('button', { name: 'Compare' }).click();
  await expect(window.locator('table.jc-table thead th[scope="col"]')).toHaveCount(3);
});
