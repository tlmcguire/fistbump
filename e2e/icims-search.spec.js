const { test, expect } = require('./fixtures');

// An iCIMS result renders like any other source: the card shows the posting with an "iCIMS"
// badge. The connector itself — the HTML list parsing, the rel="next" pagination and the
// schema.org detail enrichment — is covered by the Go tests in backend/internal/connectors/ats.

const posting = {
  source: 'icims', board: 'careers-acme', external_id: '4001',
  position_title: 'Data Engineer', company_name: 'Acme', location: 'Austin, TX', work_mode: 'On-site',
  updated_at: new Date().toISOString(),
  raw_text: 'Data Engineer\n\nBuild pipelines with Python.\n',
  listing_url: 'https://careers-acme.icims.com/jobs/4001/data-engineer/job',
  pay_min: 120000, pay_max: 150000,
};

test('an iCIMS posting renders with its source badge', async ({ window }) => {
  await window.evaluate(rows => {
    window.api.connectors.search = () => Promise.resolve({
      postings: rows, matched: rows.length, boards_searched: 1, boards_total: 1,
      postings_scanned: rows.length, errors: [],
    });
  }, [posting]);
  await window.evaluate(() => window.App.openTab('tab-find'));
  //The Find view loads on demand; wait until it is mounted so its form handlers are bound.
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');

  const card = window.locator('#result-list .result').first();
  await expect(card.locator('.result-open')).toContainText('Data Engineer');
  await expect(card.locator('.result-source')).toHaveText('iCIMS');
});
