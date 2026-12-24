const { test, expect } = require('./fixtures');

// Item 109: a watched board with no posting seen locally is flagged quiet in Settings.
test('a watched board with no postings is flagged quiet', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
  });
  await window.evaluate(() => window.App.openSettings('search'));
  await expect(window.locator('#settings-pane')).toBeVisible();
  await window.locator('#watchlist-input').fill('ghost');
  await window.locator('#watchlist-add').click();
  await expect(window.locator('#watchlist-quiet')).toContainText('Quiet for 30+ days');
  await expect(window.locator('#watchlist-quiet')).toContainText('greenhouse:ghost');
  const quiet = await window.evaluate(() => window.api.watchlist.quiet({}));
  expect(quiet.find(e => e.board === 'greenhouse:ghost')?.quiet).toBe(true);
});
