const { test, expect } = require('./fixtures');

// Item 44: every search result carries a deterministic "why this matched" line — chips from the
// backend's match facts (title words, queried place, pay in range). The search backend is real,
// but the boards are the internet, so the answers are staged with the facts a real search would
// have sent.

const posting = (n, match) => ({
  source: 'greenhouse', board: 'acme', external_id: String(6000 + n),
  position_title: 'Data Engineer', company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  pay_min: 120000, pay_max: 150000, updated_at: new Date().toISOString(),
  raw_text: 'Data Engineer\n\nRequirements:\n- SQL\n',
  listing_url: `https://boards.greenhouse.io/acme/jobs/${6000 + n}`,
  ...(match ? { match } : {}),
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

async function stageSearch(window, rows) {
  await window.evaluate(initial => {
    window.__answers = [initial];
    window.api.connectors.search = () => Promise.resolve(window.__answers.shift());
  }, rows);
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');
}

test('a result shows why it matched, from the search the app already ran', async ({ window }) => {
  await stageSearch(window, result([posting(1, {
    title_terms: ['data engineer'], location: 'Boston', pay_in_range: true,
  })]));

  const chips = window.locator('#result-list .result').first().locator('.signal[data-kind="match"]');
  await expect(chips).toHaveCount(3); // title, place, pay — no skills were queried
  const texts = await chips.evaluateAll(nodes => nodes.map(n => n.textContent));
  const joined = texts.join(' | ');
  expect(joined).toContain('Title');
  expect(joined).toContain('data engineer');
  expect(joined).toContain('Place');
  expect(joined).toContain('Boston');
  expect(joined).toContain('Pay');
  expect(joined).toContain('In your range');
});

test('a result the facts say nothing about shows no match chips', async ({ window }) => {
  await stageSearch(window, result([posting(2, null)]));
  await expect(window.locator('#result-list .result').first()).toBeVisible();
  await expect(window.locator('#result-list .result').first().locator('.signal[data-kind="match"]')).toHaveCount(0);
});