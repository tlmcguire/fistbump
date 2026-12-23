const { test, expect } = require('./fixtures');

// Item 78: when every source is unreachable the search says `offline: true`, and Find shows a calm banner
// instead of a silent empty list. The backend marker is proven by the Go tests; the backend is local, so this
// stubs the search response the way the app would receive it with the network down.

const posting = n => ({
  source: 'greenhouse', board: 'acme', external_id: String(3000 + n),
  position_title: `Data Analyst ${n}`, company_name: 'Acme', location: 'Remote', work_mode: 'Remote',
  updated_at: new Date().toISOString(), raw_text: `Data Analyst ${n}\n\nRequirements:\n- SQL\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${3000 + n}`,
});

// The first search answers as offline; once `window.__online` is true the same search answers normally.
async function stage(window, { cached }) {
  await window.evaluate(rows => {
    window.__online = false;
    window.__searches = 0;
    window.api.connectors.search = () => {
      window.__searches++;
      const live = window.__online;
      const postings = live || rows.length ? rows : [];
      return Promise.resolve({
        postings, matched: postings.length, boards_searched: live || rows.length ? 3 : 0, boards_total: 3,
        boards_cached: live ? 0 : rows.length ? 3 : 0, postings_scanned: postings.length,
        offline: !live, from_cache: live ? 0 : rows.length,
        errors: live ? [] : [{ board: 'acme', message: 'could not be reached; showing the saved listing', network: true }],
      });
    };
  }, cached);
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data analyst');
  await window.locator('#search-keywords').press('Enter');
}

test('offline search shows the cached results with a calm banner, and Try again clears it', async ({ window }) => {
  await stage(window, { cached: [posting(1), posting(2)] });
  const banner = window.locator('#result-offline');
  await expect(banner).toBeVisible();
  await expect(banner).toContainText('You appear to be offline. Showing 2 cached results from 3 saved boards.');
  await expect(window.locator('#result-list .result')).toHaveCount(2);
  //calm: a note and one quiet button, not an alert
  await expect(banner).toHaveAttribute('role', 'status');
  await expect(banner.locator('button')).toHaveText('Try again');

  await window.evaluate(() => { window.__online = true; });
  await banner.locator('button').click();
  await expect.poll(() => window.evaluate(() => window.__searches)).toBe(2);
  await expect(banner).toBeHidden();
  await expect(window.locator('#result-list .result')).toHaveCount(2);
});

test('offline with nothing saved says so instead of "no results"', async ({ window }) => {
  await stage(window, { cached: [] });
  const banner = window.locator('#result-offline');
  await expect(banner).toContainText('Nothing is saved on this computer for this search yet');
  await expect(window.locator('#result-list .result')).toHaveCount(0);
  await expect(window.locator('#result-empty')).toBeHidden();
});

test('the banner clears itself when the browser comes back online', async ({ window }) => {
  await stage(window, { cached: [posting(1)] });
  const banner = window.locator('#result-offline');
  await expect(banner).toContainText('Showing 1 cached result from 3 saved boards.');
  await window.evaluate(() => window.dispatchEvent(new Event('online')));
  await expect(banner).toBeHidden();
});
