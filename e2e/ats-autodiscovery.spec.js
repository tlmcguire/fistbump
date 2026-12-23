const { test, expect } = require('./fixtures');

// Item 88: "Find careers board". The probe itself (extraction, SSRF refusal, verification, the probe budget)
// is covered by the Go tests in backend/internal/connectors/discover. Here the discover call is stubbed, and
// the real backend keeps the watchlist, so these specs check what the person sees and that nothing is added
// until they confirm.

const found = {
  matches: [{
    ats: 'lever', token: 'acmecorp', company: 'Acme Corp', jobs_found: 5, confidence: 'medium',
    evidence: ['tried the name “Acme Corp” as a board name', 'the board is open and lists postings'],
    sample_titles: ['Data Engineer', 'Designer'],
  }],
  ambiguous: false, probes: 3, truncated: false, rate_limited: false, unavailable: false, message: '',
};

const stub = (window, result) => window.evaluate(r => {
  window.__discoverCalls = [];
  window.api.connectors.discover = body => { window.__discoverCalls.push(body); return Promise.resolve(r); };
}, result);

const watchlist = window => window.evaluate(async () => (await window.api.settings.get())['connectors.custom_boards'] || []);

test('the company view finds a board, shows evidence, and adds it only on confirm', async ({ window }) => {
  await stub(window, found);
  await window.evaluate(() => window.CompanyDrawer.open('Acme Corp'));
  const drawer = window.locator('dialog.company-drawer[open]');
  await drawer.getByRole('button', { name: 'Find careers board' }).click();

  const finder = window.locator('dialog.board-finder[open]');
  await expect(finder.locator('#bf-company')).toHaveValue('Acme Corp');
  const card = finder.locator('.board-finder-match');
  await expect(card).toHaveCount(1);
  await expect(card).toContainText('Lever · acmecorp');
  await expect(card).toContainText('5 open postings');
  await expect(card).toContainText('Likely match');
  await expect(card).toContainText('the board is open and lists postings');
  await expect(card).toContainText('Data Engineer');
  expect(await window.evaluate(() => window.__discoverCalls)).toEqual([{ company: 'Acme Corp' }]);

  // found is not added: the watchlist is untouched until the button is pressed
  expect(await watchlist(window)).toEqual([]);
  await card.getByRole('button', { name: 'Add this board' }).click();
  await expect(card).toContainText('Added Lever board acmecorp to your watchlist.');
  expect(await watchlist(window)).toEqual(['lever:acmecorp']);
});

test('the watchlist field offers Find careers board for a pasted careers page', async ({ window }) => {
  await stub(window, { ...found, matches: [{ ...found.matches[0], ats: 'greenhouse', token: 'acme', confidence: 'high' }] });
  await window.evaluate(() => window.App.openSettings?.('search', 'job-sources'));
  const input = window.locator('#watchlist-input');
  await input.scrollIntoViewIfNeeded();
  await input.fill('https://acme.example/careers');
  await window.locator('#watchlist-find').click();

  const finder = window.locator('dialog.board-finder[open]');
  await expect(finder.locator('.board-finder-match')).toContainText('Greenhouse · acme');
  expect(await window.evaluate(() => window.__discoverCalls)).toEqual([{ url: 'https://acme.example/careers' }]);
  await finder.locator('.board-finder-match').getByRole('button', { name: 'Add this board' }).click();
  await expect(window.locator('#watchlist-list')).toContainText('greenhouse:acme');
  expect(await watchlist(window)).toEqual(['greenhouse:acme']);
});

test('several matches preselect nothing, and no match says so', async ({ window }) => {
  const two = { ...found, ambiguous: true, matches: [found.matches[0], { ...found.matches[0], ats: 'ashby', token: 'acme' }] };
  await stub(window, two);
  await window.evaluate(() => window.BoardFinder.open({ company: 'Acme' }));
  const finder = window.locator('dialog.board-finder[open]');
  await expect(finder.locator('.board-finder-match')).toHaveCount(2);
  await expect(finder.locator('.board-finder-status')).toContainText('More than one board looks like a match');
  await expect(finder.locator('.board-finder-match button.primary')).toHaveCount(0);
  expect(await watchlist(window)).toEqual([]);

  await stub(window, { matches: [], ambiguous: false, message: 'No public board was found. The company may use a different system or a different board name.' });
  await finder.locator('#bf-company').fill('Nobody');
  await finder.getByRole('button', { name: 'Find board' }).click();
  await expect(finder.locator('.board-finder-match')).toHaveCount(0);
  await expect(finder.locator('.board-finder-status')).toContainText('No public board was found');
});

test('a refused address shows the backend message', async ({ window }) => {
  await window.evaluate(() => {
    window.api.connectors.discover = () => Promise.reject(new Error('That address points at this computer or a private network, so Fistbump will not open it.'));
  });
  await window.evaluate(() => window.BoardFinder.open({ url: 'http://192.168.0.1/' }));
  await expect(window.locator('dialog.board-finder .board-finder-status')).toContainText('private network');
});
