const { test, expect } = require('./fixtures');

// Item 65: the Find tab's "Pay and cost of living" section carries a small Visual/Numeric
// toggle: its tables of numbers, or a monthly pay-flow diagram drawn from the very same
// lifestyle figures the tables use, so the two views can never disagree.

const posting = n => ({
  source: 'greenhouse', board: 'acme', external_id: String(4000 + n), id: undefined,
  position_title: 'Data Engineer', company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  pay_min: 120000, pay_max: 150000, updated_at: new Date().toISOString(),
  raw_text: `Data Engineer\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${4000 + n}`,
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

// The search backend is the real one, but the boards are the internet, so the answers are staged.
async function stageSearch(window, rows) {
  await window.evaluate(initial => {
    window.__answers = [initial];
    window.api.connectors.search = () => Promise.resolve(window.__answers.shift());
  }, rows);
}

async function openResult(window, row) {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  });
  await stageSearch(window, result(row));
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');
  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText(row[0].position_title);
  await expect(window.locator('#cost .cost-visual-toggle')).toBeVisible(); //the analysis renders async
}

//the amount in a row of the monthly budget table, readable while the table is hidden
const amountOf = async (window, rowText) => {
  const row = window.locator('#cost .cost-table tr', { hasText: rowText }).first();
  const text = await row.evaluate(node => node.textContent);
  const m = text.match(/\$[\d,]+/);
  expect(m, `amount in row ${rowText}`).toBeTruthy();
  return m[0];
};

test('the cost section toggles between its tables and the pay-flow diagram', async ({ window }) => {
  await openResult(window, [posting(1)]);

  const toggle = window.locator('#cost .cost-visual-toggle');
  await expect(toggle).toHaveText('Visual');
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await expect(window.locator('#cost .cost-numeric')).toBeVisible();
  await expect(window.locator('#cost .cost-visual')).toBeHidden();

  await toggle.click();
  await expect(toggle).toHaveText('Numeric');
  await expect(toggle).toHaveAttribute('aria-pressed', 'true');
  await expect(window.locator('#cost .cost-numeric')).toBeHidden();
  await expect(window.locator('#cost .cost-visual')).toBeVisible();

  //the diagram reflects the table: the same pay, tax, take-home and left-over figures
  const flow = window.locator('#cost .cost-flow-svg');
  await expect(flow).toHaveCount(1);
  const aria = await flow.getAttribute('aria-label');
  expect(aria).toContain(await amountOf(window, 'Pay per month, before tax'));
  expect(aria).toContain(await amountOf(window, 'Expected taxes'));
  expect(aria).toContain(await amountOf(window, 'Take-home pay per month'));
  const leftRow = window.locator('#cost .cost-table tr.cost-left');
  const leftText = await leftRow.evaluate(node => node.textContent);
  expect(aria).toMatch(leftText.includes('Short by') ? /short by \$[\d,]+/ : /left over \$[\d,]+/);
  expect(aria).toContain((leftText.match(/\$[\d,]+/) || [])[0]);

  await toggle.click();
  await expect(window.locator('#cost .cost-numeric')).toBeVisible();
  await expect(window.locator('#cost .cost-visual')).toBeHidden();
  await expect(toggle).toHaveText('Visual');
});

test('the toggle is per viewing: opening another listing starts on the numbers', async ({ window }) => {
  const rows = [posting(1), { ...posting(2), position_title: 'Backend Engineer' }];
  await openResult(window, rows);
  await window.locator('#cost .cost-visual-toggle').click();
  await expect(window.locator('#cost .cost-visual')).toBeVisible();

  //open the second result from the same staged answers
  const next = result([rows[1]]);
  await window.evaluate(r => { window.__answers.push(r); }, next);
  //a fresh query, so the staged answer replaces the list rather than joining it as a new match
  await window.locator('#search-keywords').fill('backend');
  await window.locator('#search-keywords').press('Enter');
  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText('Backend Engineer');
  await expect(window.locator('#cost .cost-visual-toggle')).toBeVisible();
  await expect(window.locator('#cost .cost-visual-toggle')).toHaveText('Visual');
  await expect(window.locator('#cost .cost-numeric')).toBeVisible();
  await expect(window.locator('#cost .cost-visual')).toBeHidden();
});