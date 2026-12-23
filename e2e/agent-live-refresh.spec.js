const { test, expect } = require('./fixtures');

// Item 64: what an agent writes shows up in the app without a manual refresh. The harness reads the
// core's event stream the way the Tauri host does; `forward` hands the frames to the page exactly as
// tauri-bridge.js re-dispatches them.
const rpc = (window, channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
  method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ channel: ch, args: a }),
}).then(r => r.json()), [channel, args]);

async function forward(window) {
  const frames = await rpc(window, 'test:takeEvents', []);
  await window.evaluate(list => {
    for (const { name, data } of list) window.dispatchEvent(new CustomEvent('fistbump:events', { detail: { name, data } }));
  }, frames);
  return frames;
}

test('an agent-saved job appears in the open Jobs list without a refresh', async ({ window }) => {
  await window.evaluate(() => window.App.go('list'));
  const view = window.locator('#view-list');
  await expect(view).toBeVisible();
  await expect(view.getByText('Agent Added Role')).toHaveCount(0);

  const out = await rpc(window, 'test:agentRequest', [{ scopes: ['jobs'], method: 'POST', path: '/v1/agent/jobs',
    body: { source: 'manual', company_name: 'Agentco', position_title: 'Agent Added Role' } }]);
  expect(out.status).toBe(201);
  const frames = await forward(window);
  expect(frames.map(f => f.name)).toContain('data-changed');
  expect(frames.find(f => f.name === 'data-changed').data).toEqual({ origin: 'agent', kinds: ['jobs'] });
  await expect(view.getByText('Agent Added Role').first()).toBeVisible();
});

test('an agent status change shows in the open Tracker', async ({ window }) => {
  const appId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', company_name: 'Trackco', position_title: 'Tracked Role' });
    return (await window.api.applications.create({ job_id: job.id })).id;
  });
  await window.evaluate(() => window.App.go('tracker'));
  const row = window.locator(`#view-tracker tr[data-id="${appId}"]`);
  await expect(row).toBeVisible();
  const stage = row.locator('select').first();
  await expect(stage).toHaveValue('Saved');
  const out = await rpc(window, 'test:agentRequest', [{ scopes: ['tracker'], method: 'PUT', path: `/v1/agent/applications/${appId}`,
    body: { status: 'Offered' } }]);
  expect(out.status).toBe(200);
  await forward(window);
  await expect(window.locator(`#view-tracker tr[data-id="${appId}"] select`).first()).toHaveValue('Offered');
});

test('reads and refused writes send no change; Connected agents shows permissions and last use', async ({ window }) => {
  await rpc(window, 'test:takeEvents', []);
  const read = await rpc(window, 'test:agentRequest', [{ scopes: ['jobs'], method: 'GET', path: '/v1/agent/jobs' }]);
  expect(read.status).toBe(200);
  const refused = await rpc(window, 'test:agentRequest', [{ mode: 'search', method: 'POST', path: '/v1/agent/jobs',
    body: { source: 'manual', company_name: 'X', position_title: 'Y' } }]);
  expect(refused.status).toBe(403);
  expect((await rpc(window, 'test:takeEvents', [])).filter(f => f.name === 'data-changed')).toEqual([]);

  await window.evaluate(() => window.App.openSettings('agents'));
  const chips = window.getByRole('list', { name: 'Permissions for E2E agent' }).first();
  await expect(chips.getByText('Manage saved jobs')).toBeVisible();
  await expect(window.locator('.agent-last-use').filter({ hasText: /Last used .*Denied/ }).first()).toBeVisible();
});
