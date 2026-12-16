const { test, expect } = require('./fixtures');

// Item 45: a quiet relevance vote on search results. The boards are the internet, so the
// answers are staged — but the vote itself goes to the real backend over the real bridge, and
// only lands in the button state when the store accepted it. Clearing, switching and the
// never-hidden rule are covered here; the reordering on the next search is covered by the Go
// tests, since the staged answer cannot re-rank itself.

const posting = (n, extra) => ({
  source: 'greenhouse', board: 'acme', external_id: String(7000 + n),
  position_title: 'Data Engineer', company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  updated_at: new Date().toISOString(),
  raw_text: 'Data Engineer\n\nRequirements:\n- SQL\n',
  listing_url: `https://boards.greenhouse.io/acme/jobs/${7000 + n}`,
  vote_key: `greenhouse/acme/${7000 + n}`,
  ...extra,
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

const voteButton = (window, row, label) =>
  window.locator('#result-list .result').nth(row).locator('.result-votes button[aria-label="' + label + '"]');

test('a search result carries a quiet relevance vote that can be cast and undone', async ({ window }) => {
  await stageSearch(window, result([posting(1)]));

  const row = window.locator('#result-list .result').first();
  await expect(row).toBeVisible();
  const up = voteButton(window, 0, 'More like this');
  const down = voteButton(window, 0, 'Fewer like this');
  await expect(up).toBeVisible();
  await expect(down).toBeVisible();
  await expect(up).toHaveAttribute('aria-pressed', 'false');

  // Casting the vote only lights the button once the real backend stored it.
  await up.click();
  await expect(up).toHaveAttribute('aria-pressed', 'true');
  await expect(down).toHaveAttribute('aria-pressed', 'false');

  // Pressing the same one again undoes it: the listing is back in its natural place.
  await up.click();
  await expect(up).toHaveAttribute('aria-pressed', 'false');
  await expect(down).toHaveAttribute('aria-pressed', 'false');

  // The other direction works the same way.
  await down.click();
  await expect(down).toHaveAttribute('aria-pressed', 'true');
});

test('switching a vote replaces it, and leaves other listings alone', async ({ window }) => {
  await stageSearch(window, result([posting(1), posting(2)]));

  const up1 = voteButton(window, 0, 'More like this');
  const down1 = voteButton(window, 0, 'Fewer like this');
  const up2 = voteButton(window, 1, 'More like this');

  await up1.click();
  await expect(up1).toHaveAttribute('aria-pressed', 'true');

  // Switching to the other side replaces the vote instead of stacking it.
  await down1.click();
  await expect(down1).toHaveAttribute('aria-pressed', 'true');
  await expect(up1).toHaveAttribute('aria-pressed', 'false');

  // The untouched listing keeps no vote, and nothing was hidden by any of it.
  await expect(up2).toHaveAttribute('aria-pressed', 'false');
  await expect(window.locator('#result-list .result')).toHaveCount(2);
});

test('a result without a vote key shows no vote control', async ({ window }) => {
  // Saved jobs and other listings are not search results: they carry no vote key, so the
  // control never appears for them.
  const {vote_key, ...withoutKey} = posting(3);
  await stageSearch(window, result([withoutKey]));
  const row = window.locator('#result-list .result').first();
  await expect(row).toBeVisible();
  await expect(row.locator('.result-votes')).toHaveCount(0);
});