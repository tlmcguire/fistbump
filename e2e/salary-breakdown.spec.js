const { test, expect } = require('./fixtures');

// Item 65: the salary-breakdown Sankey in the tracker's offer comparison. The compare
// endpoint returns a deterministic breakdown per offer; the dialog draws it as inline
// SVG with a table fallback, and remembers deduction assumptions between dialogs.

const seedOffers = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const acme = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', pay_min: 150000, pay_max: 150000 });
  const bloom = await window.api.jobs.create({ source: 'manual', position_title: 'Data Analyst', company_name: 'Bloomberry', pay_min: 120000, pay_max: 120000 });
  await window.api.applications.create({ job_id: acme.id, status: 'Offered' });
  await window.api.applications.create({ job_id: bloom.id, status: 'Offered' });
});

const openCompare = async window => {
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('tr[data-id]');
  await window.locator('button.tr3-tool', { hasText: 'Compare offers' }).click();
  const dialog = window.locator('dialog.compare-dialog');
  await dialog.waitFor();
  return dialog;
};

// SVG <title> tooltips need textContent, not innerText.
const svgTitles = dialog => dialog.evaluate(() =>
  [...document.querySelectorAll('svg.sankey-svg title')].map(t => t.textContent));

test('compare dialog draws the salary-breakdown sankey with deductions', async ({ window }) => {
  await seedOffers(window);
  const dialog = await openCompare(window);
  await expect(dialog.locator('.compare-card')).toHaveCount(2);

  // Deduction estimates on the Acme card: 30% tax, 6% retirement.
  // The deduction fields run signing, tax, retirement, insurance.
  const acme = dialog.locator('.compare-card', { hasText: 'Acme' });
  const ded = acme.locator('.compare-deductions input');
  await ded.nth(1).fill('30');
  await ded.nth(2).fill('6');
  await dialog.locator('button.primary', { hasText: 'Recalculate' }).click();

  const sankey = dialog.locator('.compare-sankey');
  await expect(sankey).toBeVisible();
  await expect(sankey.locator('svg.sankey-svg')).toHaveCount(2);

  // Hand-computed arithmetic: Acme gross 150000, tax 45000, retirement 9000, net 96000.
  // Bloomberry has no deductions entered, so its net equals its gross.
  const figs = await sankey.locator('.sankey-figs').allInnerTexts();
  expect(figs.some(f => f.includes('Gross $150,000') && f.includes('Net (est.) $96,000'))).toBe(true);
  expect(figs.some(f => f.includes('Gross $120,000') && f.includes('Net (est.) $120,000'))).toBe(true);

  const titles = await svgTitles(dialog);
  expect(titles.some(t => t && t.includes('Taxes') && t.includes('$45,000'))).toBe(true);
  expect(titles.some(t => t && t.includes('Retirement') && t.includes('$9,000'))).toBe(true);
  expect(titles.some(t => t && t.includes('Net (est.)') && t.includes('$96,000'))).toBe(true);

  // The accessible table fallback carries the same numbers.
  const table = sankey.locator('.compare-sankey-table');
  await table.locator('summary').click();
  const text = await table.innerText();
  expect(text).toContain('$150,000');
  expect(text).toContain('$96,000');
  expect(text).toContain('$45,000');
  expect(text).toContain('$120,000');
});

test('sankey shows gross only when no deductions are entered', async ({ window }) => {
  await seedOffers(window);
  const dialog = await openCompare(window);
  await dialog.locator('button.primary', { hasText: 'Recalculate' }).click();

  const sankey = dialog.locator('.compare-sankey');
  await expect(sankey).toBeVisible();
  const titles = await svgTitles(dialog);
  expect(titles.some(t => t && t.includes('Net (est.)'))).toBe(true);
  expect(titles.some(t => t && t.includes('Taxes'))).toBe(false);
  const figs = await sankey.locator('.sankey-figs').allInnerTexts();
  expect(figs.some(f => f.includes('Gross $150,000') && f.includes('Net (est.) $150,000'))).toBe(true);
});

test('deduction assumptions are remembered between dialogs', async ({ window }) => {
  await seedOffers(window);
  let dialog = await openCompare(window);
  const first = dialog.locator('.compare-card').first();
  await first.locator('.compare-deductions input').nth(1).fill('30');
  await dialog.locator('button.primary', { hasText: 'Recalculate' }).click();
  await dialog.locator('.compare-sankey').waitFor();
  await dialog.locator('button', { hasText: 'Close' }).click();

  dialog = await openCompare(window);
  // The last set of deductions is the starting point of the next dialog.
  await expect(dialog.locator('.compare-card').first().locator('.compare-deductions input').nth(1)).toHaveValue('30');
});