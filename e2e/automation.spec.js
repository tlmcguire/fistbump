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
  await expect(window.locator('#view-automations #automations-heading')).toHaveText('Automations');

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
  await expect(window.locator('#view-automations #automations-heading')).toBeVisible();
});