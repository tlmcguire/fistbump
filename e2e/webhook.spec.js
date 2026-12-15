const { test, expect } = require('./fixtures');
const http = require('node:http');

// Item 39: webhook / script hooks. A stage change publishes application-status on
// the bus, and the configured local webhook receives one JSON POST {event, at,
// data}. Remote addresses need the explicit acknowledgement; the Automations
// test button delivers a synchronous test hook.

async function withHookServer(fn) {
  const received = [];
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', chunk => { body += chunk; });
    req.on('end', () => {
      try { received.push(JSON.parse(body)); } catch { received.push({ raw: body }); }
      res.writeHead(200);
      res.end('ok');
    });
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const url = `http://127.0.0.1:${server.address().port}/hook`;
  try {
    await fn(url, received);
  } finally {
    server.close();
  }
}

const waitFor = async (cond, timeoutMs = 6000) => {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (cond()) return true;
    await new Promise(resolve => setTimeout(resolve, 50));
  }
  return false;
};

test('a stage change delivers application-status to the local webhook', async ({ window }) => {
  await withHookServer(async (url, received) => {
    await window.evaluate(async webhookUrl => {
      await window.api.resume.putProfile({ full_name: 'Ada Lovelace', summary: 'Analyst.' });
      await window.api.settings.put({ 'automation.webhook_url': webhookUrl });
    }, url);
    const jobId = await window.evaluate(async () => {
      const job = await window.api.jobs.create({ source: 'manual', company_name: 'Acme', position_title: 'Analyst' });
      return job.id;
    });
    const appId = await window.evaluate(async id => {
      const app = await window.api.applications.create({ job_id: id });
      return app.id;
    }, jobId);

    // Moving the stage fires the whitelisted event; the dispatcher POSTs it.
    await window.evaluate(async ([id, status]) => {
      await window.FistBumpAPI.request(() => window.api.applications.update(id, { status }));
    }, [appId, 'Applied']);

    const delivered = await waitFor(() => received.some(body => body.event === 'application-status'));
    expect(delivered).toBe(true);
    const body = received.find(entry => entry.event === 'application-status');
    expect(body.at).toBeTruthy();
    expect(body.data.id).toBe(appId);
    expect(body.data.status).toBe('Applied');
    // The payload carries ids and names only — no resume text, no pay figures.
    expect(Object.keys(body.data).sort()).toEqual(['id', 'job_id', 'status']);

    // The Automations view carries the webhook controls and the test button.
    await window.evaluate(() => { window.App.go('automations'); });
    await expect(window.locator('#view-intelligence #automations-webhook')).toBeVisible();
    await expect(window.locator('#automations-webhook-url')).toHaveValue(url);
    await window.locator('#automations-webhook-test').click();
    await expect(window.locator('#automations-webhook')).toContainText('Test hook delivered.');
    const testDelivered = await waitFor(() => received.some(entry => entry.event === 'test'));
    expect(testDelivered).toBe(true);
  });
});

test('remote webhook addresses are refused without the acknowledgement', async ({ window }) => {
  const message = await window.evaluate(async () => {
    try {
      await window.FistBumpAPI.request(() => window.api.settings.put({ 'automation.webhook_url': 'https://example.com/hook' }));
      return null;
    } catch (err) {
      return err.message;
    }
  });
  expect(message).toBeTruthy();
  expect(message).toContain('acknowledgement');

  // With the acknowledgement in the same request it is accepted, and unknown
  // event names are refused.
  await window.evaluate(async () => {
    await window.FistBumpAPI.request(() => window.api.settings.put({
      'automation.webhook_allow_remote': 'on',
      'automation.webhook_url': 'https://example.com/hook',
    }));
  });
  const unknown = await window.evaluate(async () => {
    try {
      await window.FistBumpAPI.request(() => window.api.settings.put({ 'automation.webhook_events': ['something-else'] }));
      return null;
    } catch (err) {
      return err.message;
    }
  });
  expect(unknown).toBeTruthy();
  expect(unknown).toContain('unknown hook event');
});