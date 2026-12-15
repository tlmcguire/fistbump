const { test, expect } = require('./fixtures');

// Item 24: cross-search dedupe awareness. Two saved searches that saw the same posting
// each say "seen in 1 search" and name the other; the Find view says the same for a
// result other searches have seen.

const rpc = (window, channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ channel: ch, args: a }),
}).then(r => r.json()), [channel, args]);

test('two saved searches that saw the same posting each say so', async ({ window }) => {
  // One catalog listing, then two saved searches over it, both run.
  expect((await rpc(window, 'test:agentConnect', ['E2E dedupe'])).ok).toBe(true);
  const out = await rpc(window, 'test:catalogImport', [{
    listing_url: 'https://boards.greenhouse.io/acme/jobs/42', company_name: 'Acme',
    position_title: 'Data Engineer', location: 'Remote', work_mode: 'Remote',
    raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
  }]);
  expect(out.error || null).toBe(null);

  const createSearch = name => window.evaluate(async searchName => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: searchName, query: { 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    return created.id;
  }, name);
  const alpha = await createSearch('Seen Alpha');
  const beta = await createSearch('Seen Beta');
  await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.runSchedule(id)), alpha);
  await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.runSchedule(id)), beta);

  // The scheduler is asynchronous: wait for both runs to land.
  for (const id of [alpha, beta]) {
    await expect.poll(async () => {
      const runs = await window.evaluate(searchId => window.FistBumpAPI.request(() => window.api.savedSearches.history(searchId)), id);
      return runs.length;
    }, { timeout: 20_000 }).toBeGreaterThan(0);
  }

  // Each view counts the other search only, and names it.
  const alphaSchedule = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.schedule(id)), alpha);
  const posting = alphaSchedule.latest_result?.postings?.[0];
  expect(posting?.seen_in_searches).toBe(1);
  expect(posting?.seen_in_search_names).toEqual(['Seen Beta']);
  expect(posting?.first_seen_at).toBeTruthy();
  const betaSchedule = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.schedule(id)), beta);
  expect(betaSchedule.latest_result?.postings?.[0]?.seen_in_search_names).toEqual(['Seen Alpha']);

  // The chip renders in the schedule dialog Home opens for the search. The harness has
  // no event bus, so Home refreshes its activity on focus — the same fallback a user
  // gets by refocusing the window.
  await window.evaluate(() => { window.App.go('home'); });
  await window.evaluate(() => window.dispatchEvent(new Event('focus')));
  await window.locator(`#home-check-${alpha}`).click();
  await expect(window.locator('.check-seen')).toContainText('seen in 1 search');
  await expect(window.locator('.check-seen')).toHaveAttribute('title', /Seen Beta/);
});

test('the Find view says a result was seen in other searches', async ({ window }) => {
  // The boards are the internet, so the answer is staged, carrying the seen fields
  // the backend enrichment adds (that half is covered by the schedule assertions above).
  await window.evaluate(seenAt => {
    window.api.connectors.search = () => Promise.resolve({
      postings: [{
        source: 'greenhouse', board: 'acme', external_id: '7',
        position_title: 'Data Engineer', company_name: 'Acme', location: 'Remote',
        work_mode: 'Remote', updated_at: new Date().toISOString(), first_seen_at: seenAt,
        listing_url: 'https://boards.greenhouse.io/acme/jobs/7',
        raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
        seen_in_searches: 2, seen_in_search_names: ['Seen Alpha', 'Seen Beta'],
      }],
      matched: 1, boards_searched: 1, boards_total: 1, postings_scanned: 1, errors: [],
    });
  }, new Date(Date.now() - 86400000).toISOString());

  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');

  await expect(window.locator('#result-list .result')).toHaveCount(1);
  await expect(window.locator('.result-seen')).toContainText('Seen in 2 searches');
  await expect(window.locator('.result-seen')).toHaveAttribute('title', /Seen Alpha, Seen Beta/);
});