const { test, expect } = require('./fixtures');

// Pay in another currency: a card shows the figures as listed with the USD conversion and the
// rate date, a pay whose currency could not be determined shows as listed, and the pay filter
// chip states that it converts. The backend conversion itself is covered by the Go tests.

const posting = (n, extra = {}) => ({
  source: 'greenhouse', board: 'acme', external_id: String(3000 + n),
  position_title: `Platform Engineer ${n}`, company_name: 'Acme', location: 'Berlin, Germany', work_mode: 'Remote',
  updated_at: new Date().toISOString(),
  raw_text: `Platform Engineer ${n}\n\nRequirements:\n- Experience with Rust\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${3000 + n}`,
  ...extra,
});

async function stage(window, postings) {
  await window.evaluate(rows => {
    window.api.connectors.search = () => Promise.resolve({
      postings: rows, matched: rows.length, boards_searched: 1, boards_total: 1,
      postings_scanned: rows.length, errors: [],
    });
  }, postings);
  await window.evaluate(() => window.App.openTab('tab-find'));
  //The Find view loads on demand; wait until it is mounted so its form handlers are bound.
  await window.evaluate(() => window.App.ensure('jobs'));
}

test('a euro posting shows its figures as listed with the USD conversion and the rate date', async ({ window }) => {
  await stage(window, [posting(1, {
    pay_min: 96786, pay_max: 107540, pay_currency: 'EUR',
    pay_raw_min: '€90,000', pay_raw_max: '€100,000', pay_rate_date: '2026-12-01',
  })]);
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');

  const card = window.locator('#result-list .result').first();
  await expect(card.locator('.result-open')).toContainText('€90,000-€100,000 ≈ $97k-$108k');
  // The pay note is the titled span about the conversion; the company link carries its own title too.
  await expect(card.locator('span[title]', { hasText: '€' })).toHaveAttribute('title', /rates of \d{4}-\d{2}-\d{2}/);
});

test('a pay whose currency could not be determined is shown as listed', async ({ window }) => {
  await stage(window, [posting(2, { pay_unknown: true, pay_raw_min: '$90,000', pay_raw_max: '$110,000' })]);
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');

  const card = window.locator('#result-list .result').first();
  await expect(card.locator('.result-open')).toContainText('$90,000-$110,000 (currency unknown)');
  await expect(card.locator('span[title]', { hasText: 'currency unknown' })).toHaveAttribute('title', /could not be determined/);
});

test('the pay filter chip states that pay is converted', async ({ window }) => {
  await stage(window, [posting(1, { pay_min: 96786, pay_max: 107540 })]);
  await window.evaluate(() => {
    document.getElementById('search-pay-min').value = '100000';
    document.getElementById('search-pay-max').value = '150000';
  });
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');
  await expect(window.locator('#result-filters')).toContainText('Pay $100k to $150k (converted)');
});