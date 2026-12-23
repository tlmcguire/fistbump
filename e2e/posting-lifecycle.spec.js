const { test, expect } = require('./fixtures');

// Item 68: posting lifecycle signals. A saved search that sees a listing's requirements
// change between two checks says "Requirements changed" on the posting; the Job page
// notes the signals its board posting carries.

const rpc = (window, channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ channel: ch, args: a }),
}).then(r => r.json()), [channel, args]);

const listing = rawText => ({
  listing_url: 'https://boards.greenhouse.io/acme/jobs/68', company_name: 'Acme',
  position_title: 'Data Engineer', location: 'Remote', work_mode: 'Remote', raw_text: rawText,
});

test('a saved search says when a posting\'s requirements changed', async ({ window }) => {
  expect((await rpc(window, 'test:agentConnect', ['E2E lifecycle'])).ok).toBe(true);
  let out = await rpc(window, 'test:catalogImport', [listing('Data Engineer\n\nRequirements:\n- Experience with SQL\n')]);
  expect(out.error || null).toBe(null);

  const id = await window.evaluate(async () => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: 'Lifecycle', query: { 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    return created.id;
  });
  const runAndWait = async count => {
    await window.evaluate(searchId => window.FistBumpAPI.request(() => window.api.savedSearches.runSchedule(searchId)), id);
    await expect.poll(async () => {
      const runs = await window.evaluate(searchId => window.FistBumpAPI.request(() => window.api.savedSearches.history(searchId)), id);
      return runs.length;
    }, { timeout: 20_000 }).toBeGreaterThanOrEqual(count);
  };

  // First check: a fresh posting carries no lifecycle signal.
  await runAndWait(1);
  let schedule = await window.evaluate(searchId => window.FistBumpAPI.request(() => window.api.savedSearches.schedule(searchId)), id);
  expect(schedule.latest_result?.postings?.[0]?.lifecycle).toBeUndefined();

  // The listing gains a requirement; the next check notices.
  out = await rpc(window, 'test:catalogImport', [listing('Data Engineer\n\nRequirements:\n- Experience with SQL\n- Kubernetes in production\n')]);
  expect(out.error || null).toBe(null);
  await runAndWait(2);
  schedule = await window.evaluate(searchId => window.FistBumpAPI.request(() => window.api.savedSearches.schedule(searchId)), id);
  expect(schedule.latest_result?.postings?.[0]?.lifecycle?.signals).toEqual(['requirements_changed']);

  // The chip renders in the schedule dialog Home opens for the search.
  await window.evaluate(() => { window.App.go('home'); });
  await window.evaluate(() => window.dispatchEvent(new Event('focus')));
  await window.locator(`#home-check-${id}`).click();
  const chip = window.locator('.check-lifecycle-requirements_changed');
  await expect(chip).toHaveText('Requirements changed');
  await expect(chip).toHaveAttribute('title', /Check what is new before applying/);
});

test('the Job page notes what its posting has been doing', async ({ window }) => {
  const id = await window.evaluate(async () => (await window.api.jobs.create({
    source: 'pasted', position_title: 'Platform Engineer', company_name: 'Acme', location: 'Berlin',
    raw_text: 'Platform Engineer\nAcme\n\nRequirements:\n- Go\n',
  })).id);
  // The signals come from searches over months, so the backend's answer is staged
  // (the backend half is covered by the Go tests).
  await window.evaluate(() => {
    const get = window.api.jobs.get;
    window.api.jobs.get = async jobId => ({
      ...(await get(jobId)),
      lifecycle: {
        signals: ['reposted', 'long_live', 'vanished'], first_seen_at: '2026-08-01T09:00:00Z',
        last_seen_at: '2026-12-01T09:00:00Z', live_days: 122, reposted_at: '2026-10-15T09:00:00Z',
        repost_count: 1, vanished_at: '2026-12-10T09:00:00Z',
      },
    });
  });
  await window.evaluate(jobId => window.JobPage.open(jobId), id);

  const note = window.locator('.job3-hero .job3-lifecycle');
  await expect(note).toBeVisible();
  await expect(note.locator('.job3-lifecycle-reposted')).toHaveText('Reposted');
  await expect(note.locator('.job3-lifecycle-long_live')).toHaveText('Live 122 days');
  await expect(note.locator('.job3-lifecycle-vanished')).toHaveText('No longer listed');
  await expect(note.locator('.job3-lifecycle-detail')).toContainText('It may be filled.');
  await expect(note.locator('.job3-lifecycle-detail')).toContainText('First seen 2026-08-01');
});

test('a Find result carries its lifecycle chips', async ({ window }) => {
  await window.evaluate(() => {
    window.api.connectors.search = () => Promise.resolve({
      postings: [{
        source: 'greenhouse', board: 'acme', external_id: '9',
        position_title: 'Data Engineer', company_name: 'Acme', location: 'Remote',
        work_mode: 'Remote', updated_at: new Date().toISOString(),
        listing_url: 'https://boards.greenhouse.io/acme/jobs/9',
        raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
        lifecycle: { signals: ['reposted'], first_seen_at: '2026-11-01T09:00:00Z', last_seen_at: '2026-12-18T09:00:00Z',
          live_days: 47, reposted_at: '2026-12-18T09:00:00Z', repost_count: 1 },
      }],
      matched: 1, boards_searched: 1, boards_total: 1, postings_scanned: 1, errors: [],
    });
  });
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');

  await expect(window.locator('#result-list .result')).toHaveCount(1);
  const chip = window.locator('.result-lifecycle-reposted');
  await expect(chip).toHaveText('Reposted');
  await expect(chip).toHaveAttribute('title', /2026-12-18/);
});
