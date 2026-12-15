const { test, expect } = require('./fixtures');

// Item 14: the freshness loop's push channel. A scheduled run finishes and the
// bus delivers it to an open stream — the same path the renderer's shared
// listener rides on in the desktop app (the harness proxies the stream because
// the bearer token never crosses into the page).
test('the event bus resyncs on connect and delivers a saved-search run', async ({ window }) => {
  // Open the bus first, so the run's event has a subscriber waiting for it.
  const bus = window.evaluate(() => new Promise((resolve, reject) => {
    const es = new EventSource('/__events');
    const timer = setTimeout(() => {
      es.close();
      reject(new Error('no saved-search-run event within 20s'));
    }, 20_000);
    let sawState = false;
    es.addEventListener('state', () => { sawState = true; });
    es.addEventListener('saved-search-run', (event) => {
      clearTimeout(timer);
      es.close();
      resolve({ sawState, data: JSON.parse(event.data) });
    });
  }));

  // A saved search over the local catalog, scheduled, then run now.
  const search = await window.evaluate(async () => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: 'E2E bus search',
      query: { 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    await api.request(() => window.api.savedSearches.runSchedule(created.id));
    return created;
  });

  const result = await bus;
  expect(result.sawState).toBe(true);
  expect(result.data.id).toBe(search.id);
  expect(result.data.name).toBe('E2E bus search');
  expect(typeof result.data.new_count).toBe('number');

  // The run is recorded, so history and the event agree.
  const history = await window.evaluate(async (id) => {
    return window.FistBumpAPI.request(() => window.api.savedSearches.history(id));
  }, search.id);
  expect(history.length).toBeGreaterThan(0);
  expect(history[0].new_count).toBe(result.data.new_count);
});

// Item 40: the Automations page mounts from the route and hosts the shipped
// schedule API plus the placeholder sections for items 17 and 16.
test('the automations page lists scheduled searches, controls and placeholders', async ({ window }) => {
  const searchId = await window.evaluate(async () => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: 'Automations page search',
      query: { keywords: ['engineer'], 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    return created.id;
  });

  await window.evaluate(() => { window.App.go("automations"); });
  await expect(window.locator('#view-intelligence #automations-heading')).toHaveText('Automations');

  // The scheduled search shows up with its frequency control and run button.
  const row = window.locator('.auto-schedule-row', { hasText: 'Automations page search' });
  await expect(row).toBeVisible();
  await expect(row.locator('select')).toHaveValue('24');

  // Changing the frequency writes through to the shipped schedule API.
  await row.locator('select').selectOption('6');
  const schedules = await window.evaluate(async () => {
    return window.FistBumpAPI.request(() => window.api.savedSearches.schedules());
  });
  const updated = schedules.find(s => s.search_id === searchId);
  expect(updated.interval_hours).toBe(6);

  // Placeholders explain what items 17 and 16 will fill in.
  await expect(window.locator('#automations-rules')).toContainText('Auto-save rules');
  await expect(window.locator('#automations-tailor')).toContainText('Auto-tailor queue');

  // The notification section carries the inline follow-ups toggle.
  await expect(window.locator('#automations-notifications #automations-notify-due')).toBeVisible();

  // The nav entry exists (marked by the router) and the palette command reaches the page.
  await expect(window.locator('#nav-automations')).toHaveCount(1);
  await window.evaluate(() => { window.App.go("home"); });
  await window.keyboard.press('Control+p');
  await window.keyboard.type('automations');
  await window.keyboard.press('Enter');
  await expect(window.locator('#view-intelligence #automations-heading')).toBeVisible();
});

// Item 17: the rule gates intake on fit and gaps. Two new catalog postings are staged
// through the agent routes (shipped product surface); one clears fit ≥ 70% with at most
// 1 missing skill and saves itself badged, the other is left alone.
test('an auto-save rule intake only the postings that clear its thresholds', async ({ window }) => {
  // A resume with SQL and Kubernetes, so fit is predictable against the postings below.
  await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.org', summary: 'Engineer.' });
    await api.resume.createExperience({ job_title: 'Engineer', company_name: 'Coastal University', start_date: '2022-01-01',
      skills: ['sql', 'kubernetes'], description: '- Wrote SQL reports\n- Ran Kubernetes clusters' });
  });

  // Stage two catalog postings. The harness keeps the agent token between the two calls.
  const rpc = (channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ channel: ch, args: a }),
  }).then(r => r.json()), [channel, args]);
  expect((await rpc('test:agentConnect', ['E2E rules'])).ok).toBe(true);
  const high = 'Data Engineer\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n';
  const low = 'Garden Designer\n\nRequirements:\n- Experience with Rust\n- Experience with Go\n';
  for (const [n, title, text] of [[1, 'Data Engineer', high], [2, 'Garden Designer', low]]) {
    const out = await rpc('test:catalogImport', [{
      listing_url: `https://boards.greenhouse.io/acme/jobs/${n}`, company_name: 'Acme',
      position_title: title, location: 'Remote', work_mode: 'Remote', raw_text: text,
    }]);
    expect(out.error || null).toBe(null);
  }

  // The search, its schedule, and the rule: fit at least 70, at most 1 missing skill.
  const searchId = await window.evaluate(async () => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: 'E2E rules search', query: { 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    await api.request(() => window.api.savedSearches.rules(created.id, { auto_save: true, min_fit: 70, max_missing: 1 }));
    return created.id;
  });

  // Run now. The scheduler is asynchronous, so wait for the run row to land.
  await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.runSchedule(id)), searchId);
  await expect.poll(async () => {
    const runs = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.history(id)), searchId);
    return runs.length;
  }, { timeout: 20_000 }).toBeGreaterThan(0);

  // Exactly one job saved, and it is the SQL/Kubernetes posting.
  const jobs = await window.evaluate(() => window.FistBumpAPI.request(() => window.api.jobs.list('')));
  const saved = jobs.filter(j => j.saved_by_rule);
  expect(saved.length).toBe(1);
  expect(saved[0].position_title).toBe('Data Engineer');

  // The run row records the intake count, so history and the badge agree.
  const history = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.history(id)), searchId);
  expect(history[0].saved_count).toBe(1);

  // The Automations page shows the rule and when it last intake.
  await window.evaluate(() => { window.App.go('automations'); });
  await expect(window.locator('#automations-rules-list')).toContainText('Fit at least 70%');
  await expect(window.locator('#automations-rules-list')).toContainText('last intake');
});

// Item 18: start at login is an opt-in OS registration. The toggle reads its state
// back from the host instead of storing a setting, so it survives a restart; the
// harness keeps the registration in localStorage, standing in for the OS entry.
// (The launch half — due searches running once at startup — is covered by
// TestRunOnLaunchRunsDueSearchesOnce in the backend suite.)
test('the start-at-login toggle persists across restarts', async ({ window, page }) => {
  await window.evaluate(() => { window.App.openSettings('desktop'); });
  const toggle = window.locator('#pref-autostart');
  await expect(toggle).toBeVisible();
  await expect(toggle).not.toBeChecked(); // ships off

  await toggle.check();
  await expect(toggle).toBeChecked();

  // Restart: the registration is read back, still on.
  await page.reload({ waitUntil: 'domcontentloaded' });
  await window.evaluate(() => { window.App.openSettings('desktop'); });
  await expect(window.locator('#pref-autostart')).toBeChecked();

  // Turning it off sticks too.
  await window.locator('#pref-autostart').uncheck();
  await page.reload({ waitUntil: 'domcontentloaded' });
  await window.evaluate(() => { window.App.openSettings('desktop'); });
  await expect(window.locator('#pref-autostart')).not.toBeChecked();
});

// Item 16: the queue endpoint tailors many jobs in one call. Three jobs queue with
// the rules engine, all reach done, and every suggestion stays pending — the queue
// only pre-runs generation, it never accepts. The Automations page hosts the
// queue's controls and they write through to settings.
test('the tailoring queue runs many jobs and leaves every suggestion pending', async ({ window }) => {
  // A profile for the rounds to improve, and three jobs to queue.
  const jobIds = await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.org', summary: 'Analyst.', skills: ['sql'] });
    const ids = [];
    for (const n of [1, 2, 3]) {
      const job = await api.jobs.create({
        source: 'pasted', position_title: `Data Engineer ${n}`, company_name: 'Acme',
        raw_text: `Data Engineer ${n}\n\nRequirements:\n- Experience with SQL\n`,
      });
      ids.push(job.id);
    }
    return ids;
  });

  const out = await window.evaluate(ids => window.FistBumpAPI.request(() => window.api.revisions.queue({ job_ids: ids, engine: 'rules' })), jobIds);
  expect(out.queued.length).toBe(3);
  expect(out.skipped.length).toBe(0);

  // Every round finishes, labeled manual, with pending suggestions only.
  for (const rev of out.queued) {
    await window.waitForFunction(async id => {
      const r = await window.FistBumpAPI.request(() => window.api.revisions.get(id));
      return r.status === 'done' || r.status === 'failed';
    }, rev.id, { timeout: 15_000 });
    const r = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.revisions.get(id)), rev.id);
    expect(r.status).toBe('done');
    expect(r.source).toBe('manual');
    expect(r.suggestions.length).toBeGreaterThan(0);
    for (const sg of r.suggestions) expect(sg.state).toBe('pending');
  }

  // The Automations page carries the queue controls.
  await window.evaluate(() => { window.App.go('automations'); });
  await expect(window.locator('#automations-tailor')).toContainText('Auto-tailor queue');
  await expect(window.locator('#automations-auto-tailor')).toBeVisible();
  await expect(window.locator('#automations-auto-tailor-fit')).toBeVisible();
  await expect(window.locator('#automations-auto-tailor-engine')).toBeVisible();

  // The toggle writes through to settings, and back off again.
  await window.locator('#automations-auto-tailor').check();
  await expect.poll(async () => {
    const settings = await window.evaluate(() => window.FistBumpAPI.request(() => window.api.settings.get()));
    return settings['automation.auto_tailor'];
  }).toBe('on');
  await window.locator('#automations-auto-tailor').uncheck();
  await expect.poll(async () => {
    const settings = await window.evaluate(() => window.FistBumpAPI.request(() => window.api.settings.get()));
    return settings['automation.auto_tailor'];
  }).toBe('off');
});

// Item 26: the runs table already stores every scheduled check; this test builds
// the visible history over it. One run finds one new posting: the Automations
// row's history strip names it, Home's weekly totals line sums the same row,
// and deleting the search removes its history from the UI.
test('run history and the weekly totals line reflect the stored runs', async ({ window }) => {
  // Stage one catalog posting for the run to find.
  const rpc = (channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ channel: ch, args: a }),
  }).then(r => r.json()), [channel, args]);
  expect((await rpc('test:agentConnect', ['E2E history'])).ok).toBe(true);
  const out = await rpc('test:catalogImport', [{
    listing_url: 'https://boards.greenhouse.io/acme/jobs/9', company_name: 'Acme',
    position_title: 'Data Engineer', location: 'Remote', work_mode: 'Remote',
    raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
  }]);
  expect(out.error || null).toBe(null);

  // The search, its schedule, and one run. The scheduler is asynchronous, so
  // wait for the run row to land.
  const searchId = await window.evaluate(async () => {
    const api = window.FistBumpAPI;
    const created = await api.request(() => window.api.savedSearches.create({
      name: 'E2E history search', query: { 'search-source': 'catalog' },
    }));
    await api.request(() => window.api.savedSearches.setSchedule(created.id, 24));
    return created.id;
  });
  await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.runSchedule(id)), searchId);
  await expect.poll(async () => {
    const runs = await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.history(id)), searchId);
    return runs.length;
  }, { timeout: 20_000 }).toBeGreaterThan(0);

  // The Automations row carries the history strip: one complete run, one new role.
  await window.evaluate(() => { window.App.go('automations'); });
  await window.locator(`#automations-history-${searchId} summary`).click();
  await expect(window.locator(`#automations-history-body-${searchId}`)).toContainText('Complete');
  await expect(window.locator(`#automations-history-body-${searchId}`)).toContainText('1 new');

  // Home's weekly totals line sums the same stored row, exactly.
  await window.evaluate(() => { window.App.go('home'); });
  await expect(window.locator('#home-search-totals')).toContainText('1 new role across 1 search this week');

  // Deleting the search removes its history from the UI.
  await window.evaluate(id => window.FistBumpAPI.request(() => window.api.savedSearches.delete(id)), searchId);
  await window.evaluate(() => { window.App.go('automations'); });
  await expect(window.locator(`#automations-history-${searchId}`)).toHaveCount(0);
});