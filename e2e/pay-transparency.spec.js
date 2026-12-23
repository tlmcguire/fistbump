const { test, expect } = require('./fixtures');

// Item 89: a posting in a place with a pay-range law carries a chip naming the law, a gentle note when
// the posting lists no pay, and the law's details opening in place. Static reference data, no network.

const posting = (n, over = {}) => ({
  source: 'greenhouse', board: 'acme', external_id: String(5000 + n), id: undefined,
  position_title: 'Data Engineer', company_name: 'Acme', location: 'Seattle, WA', work_mode: 'Hybrid',
  pay_min: 0, pay_max: 0, updated_at: new Date().toISOString(),
  raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
  listing_url: `https://boards.greenhouse.io/acme/jobs/${5000 + n}`, ...over,
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

async function openResult(window, row, home) {
  await window.evaluate(async home => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.', home_location: home });
  }, home || '');
  await window.evaluate(initial => {
    window.__answers = [initial];
    window.api.connectors.search = () => Promise.resolve(window.__answers.shift());
  }, result(row));
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');
  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText(row[0].position_title);
  await expect(window.locator('#cost .cost-title')).toBeVisible(); //the analysis renders async
}

test('a posting without pay in Washington shows the law chip and a gentle note', async ({ window }) => {
  await openResult(window, [posting(1)]);
  await expect(window.locator('#cost .pay-law-chip')).toHaveText('Washington requires pay ranges in postings');
  await expect(window.locator('#cost .pay-law-note')).toContainText('This posting lists no pay, though the law may require it');
  await window.locator('#cost .pay-law-details summary').click();
  const details = window.locator('#cost .pay-law-details');
  await expect(details).toContainText('RCW 49.58.110');
  await expect(details).toContainText('Covers employers with 15 or more employees');
  await expect(details).toContainText('Reference data as of 20');
  await expect(details).toContainText('not legal advice');
  await expect(details.locator('a')).toHaveAttribute('href', /^https:\/\/app\.leg\.wa\.gov\//);
});

test('a posting that lists its pay gets the chip but no note', async ({ window }) => {
  await openResult(window, [posting(2, { pay_min: 140000, pay_max: 170000 })]);
  await expect(window.locator('#cost .pay-law-chip')).toBeVisible();
  await expect(window.locator('#cost .pay-law-note')).toHaveCount(0);
});

test('a place with no law shows nothing', async ({ window }) => {
  await openResult(window, [posting(3, { location: 'Austin, TX' })]);
  await expect(window.locator('#cost .pay-law')).toHaveCount(0);
});

test('a remote role is judged by the home location', async ({ window }) => {
  await openResult(window, [posting(4, { location: 'Remote', work_mode: 'Remote' })], 'Denver, CO');
  await expect(window.locator('#cost .pay-law-chip')).toHaveText('Colorado may require pay ranges in postings for remote roles');
});
