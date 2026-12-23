const { test, expect } = require('./fixtures');

// Item 69: Settings > Data and privacy lists every request that left this computer, grouped by where it
// went, and clears the log only after a second press.
test('the outbound log lists requests by destination and clears after confirming', async ({ window }) => {
  const rpc = (channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ channel: ch, args: a }),
  }).then(r => r.json()), [channel, args]);

  // The backend may check a data feed at launch, at any moment, so the assertions below look only at
  // the destinations this test reports.
  // The same route the desktop shell reports its own requests with. The query and the calendar's
  // secret path must never show.
  expect((await rpc('test:outboundReport', [{ url: 'https://fistbump-relay.tymcg.workers.dev/v1/listings?token=E2ESECRET', purpose: 'Community relay', method: 'POST', status: 201, sent: 2048, received: 512 }])).recorded).toBe(true);
  expect((await rpc('test:outboundReport', [{ url: 'https://fistbump-relay.tymcg.workers.dev/v1/boards', purpose: 'Community relay', method: 'GET', status: 200, sent: 0, received: 1000 }])).recorded).toBe(true);
  expect((await rpc('test:outboundReport', [{ url: 'https://calendar.example.com/private/E2ECALENDAR/basic.ics', purpose: 'Calendar feed', method: 'GET', status: 200, received: 300 }])).recorded).toBe(true);

  await window.locator('#tab-settings').click();
  await expect(window.locator('#settings-pane')).toBeVisible();
  await window.getByRole('link', { name: 'Data and privacy' }).click();
  await expect(window.getByRole('heading', { name: 'What left my machine' })).toBeVisible();

  await expect(window.locator('#outbound-summary')).toContainText(/\d+ requests to \d+ destinations/);
  const groups = window.locator('#outbound-groups .outbound-group');
  const calendar = groups.filter({ hasText: 'calendar.example.com' });
  await expect(calendar.locator('summary')).toContainText('Calendar feed');
  const relay = groups.filter({ hasText: 'fistbump-relay.tymcg.workers.dev' });
  await expect(relay.locator('summary')).toContainText('Community relay');
  await expect(relay.locator('summary')).toContainText('2 requests');
  await expect(relay.locator('summary')).toContainText('2.0 KB sent');
  await expect(relay.locator('summary')).toContainText('1.5 KB received');
  await relay.locator('summary').click();
  await expect(relay.locator('tbody tr')).toHaveCount(2);
  await expect(relay.locator('tbody')).toContainText('/v1/listings');

  const panel = window.locator('section[aria-labelledby="set-outbound"]');
  await expect(panel).not.toContainText('E2ESECRET');
  await expect(panel).not.toContainText('E2ECALENDAR');

  // The first press only asks; the second clears.
  const clear = window.locator('#outbound-clear');
  await clear.click();
  await expect(clear).toHaveText('Clear the log?');
  await expect(relay).toHaveCount(1);
  await clear.click();
  await expect(window.locator('#outbound-status')).toContainText('Log cleared.');
  await expect(relay).toHaveCount(0);
  await expect(calendar).toHaveCount(0);
});
