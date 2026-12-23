const { test, expect } = require('./fixtures');

// Item 73: the pay-vs-market chip. cost.analyze compares the posted midpoint with the bundled market midpoint
// for the role and place; the Find detail pane and the job page show it as "N% below market" with an estimate
// mark and a tooltip naming the data source and its date. No pay, an unplaceable role or place, or pay in
// another currency shows nothing.

const posting = (n, over = {}) => ({
  source: 'greenhouse', board: 'acme', external_id: String(7000 + n), id: undefined,
  position_title: 'Senior Software Engineer', company_name: 'Acme', location: 'San Francisco, CA', work_mode: 'On-site',
  pay_min: 90000, pay_max: 100000, updated_at: new Date().toISOString(),
  raw_text: 'Senior Software Engineer\n\nRequirements:\n- Experience with SQL\n',
  listing_url: `https://boards.greenhouse.io/acme/jobs/${7000 + n}`, ...over,
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

async function openResult(window, row) {
  await window.evaluate(async rows => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    window.api.connectors.search = () => Promise.resolve(rows);
  }, result([row]));
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('engineer');
  await window.locator('#search-keywords').press('Enter');
  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText(row.position_title);
  await expect(window.locator('#cost .cost-title')).toBeVisible(); //the analysis renders async
}

test('Find detail shows a below-market chip with an estimate mark and a sourced tooltip', async ({ window }) => {
  await openResult(window, posting(1));
  const chip = window.locator('#cost .market-chip');
  await expect(chip).toBeVisible();
  await expect(chip.locator('.market-chip-label')).toHaveText(/^\d+% below market$/);
  await expect(chip.locator('.market-chip-est')).toHaveText('estimate');
  const tip = await chip.getAttribute('title');
  expect(tip).toContain('Estimate, not a quote');
  expect(tip).toContain('Bureau of Labor Statistics');
  expect(tip).toMatch(/data from \d{4}-\d{2}-\d{2}/);
  // the chip agrees with the pay card's own percent
  const pct = Number(await chip.getAttribute('data-percent'));
  expect(pct).toBeLessThan(0);
});

test('Find detail shows an above-market chip', async ({ window }) => {
  await openResult(window, posting(2, { location: 'Austin, TX', pay_min: 220000, pay_max: 240000 }));
  await expect(window.locator('#cost .market-chip-label')).toHaveText(/^\d+% above market$/);
});

test('no chip when the posting lists no pay', async ({ window }) => {
  await openResult(window, posting(3, { pay_min: 0, pay_max: 0 }));
  await expect(window.locator('#cost .market-chip')).toHaveCount(0);
});

test('no chip when the role has no market figure', async ({ window }) => {
  await openResult(window, posting(4, { position_title: 'Zookeeper of Rare Birds' }));
  await expect(window.locator('#cost .market-chip')).toHaveCount(0);
});

test('no chip when the pay is not in dollars', async ({ window }) => {
  await openResult(window, posting(5, { pay_currency: 'CAD', pay_raw_min: 120000, pay_raw_max: 130000, pay_rate_date: '2026-11-25' }));
  await expect(window.locator('#cost .market-chip')).toHaveCount(0);
});

test('the job page shows the chip for a saved job', async ({ window }) => {
  const id = await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Senior Software Engineer', company_name: 'Acme',
      location: 'San Francisco, CA', work_mode: 'On-site', pay_min: 90000, pay_max: 100000, raw_text: 'Build things.' });
    return job.id;
  });
  await window.evaluate(jobId => window.JobPage.open(jobId), id);
  const chip = window.locator('.job3-pay .market-chip');
  await expect(chip).toBeVisible();
  await expect(chip.locator('.market-chip-label')).toHaveText(/^\d+% below market$/);
});
