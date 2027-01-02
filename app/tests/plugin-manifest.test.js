const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const examples = path.join(__dirname, '..', '..', 'plugins-example');
const manifests = fs.readdirSync(examples, { withFileTypes: true }).filter(d => d.isDirectory())
  .map(d => [d.name, JSON.parse(fs.readFileSync(path.join(examples, d.name, 'plugin.json'), 'utf8'))]);

async function checker() { return import('../../plugin-catalog/check-manifest.mjs'); }

test('every example plugin passes the standalone manifest checker', async () => {
  const { checkManifest } = await checker();
  assert.ok(manifests.length >= 3);
  for (const [name, manifest] of manifests) assert.deepStrictEqual(checkManifest(manifest), [], name);
});

test('the checker names what is wrong', async () => {
  const { checkManifest } = await checker();
  const [, good] = manifests[0];
  const run = patch => checkManifest({ ...structuredClone(good), ...patch }).join('\n');
  assert.match(run({ id: 'Bad Id' }), /manifest\.id/);
  assert.match(run({ extra: 1 }), /unknown field "extra"/);
  assert.match(run({ commands: [] }), /at least 1/);
  assert.match(run({ commands: [{ id: 'a', label: 'A', view: 'nowhere' }] }), /view/);
  assert.match(run({ commands: [{ id: 'a', label: 'A', view: 'home', preset: {} }] }), /exactly one/);
  assert.match(run({ commands: [{ id: 'a', label: 'A', view: 'home' }, { id: 'a', label: 'B', view: 'find' }] }), /duplicate command id/);
  assert.match(run({ min_app_version: '2.0.0', max_app_version: '1.0.0' }), /above max_app_version/);
  assert.match(run({ homepage: 'http://example.com' }), /homepage/);
});

test('the checker rejects a preset the app would reject', async () => {
  const { checkManifest } = await checker();
  const [, good] = manifests[0];
  const bad = { ...structuredClone(good), commands: [{ id: 'p', label: 'P', preset: { work_mode: 'Anywhere' } }] };
  assert.match(checkManifest(bad).join('\n'), /work_mode/);
});

test('widget manifests are validated without crashing on malformed entries', async () => {
  const { checkManifest } = await checker();
  const daily = manifests.find(([name]) => name === 'daily-review')[1];
  const widgetOnly = structuredClone(daily);
  delete widgetOnly.commands;
  assert.deepStrictEqual(checkManifest(widgetOnly), []);
  const noActions = structuredClone(widgetOnly);
  delete noActions.widgets;
  assert.match(checkManifest(noActions).join('\n'), /at least one command or Home widget/);
  assert.match(checkManifest({ ...daily, widgets: [null] }).join('\n'), /must be object/);
  assert.match(checkManifest({ ...daily, widgets: [{ id: 'x', label: 'X', type: 'links', items: [null] }] }).join('\n'), /must be object/);
  assert.match(checkManifest({ ...daily, widgets: [{ id: 'x', label: 'X', type: 'links' }] }).join('\n'), /items needs at least one/);
  assert.match(checkManifest({ ...daily, widgets: [{ id: 'x', label: 'X', type: 'note' }] }).join('\n'), /text is required/);
  assert.match(checkManifest({ ...daily, widgets: [
    { id: 'x', label: 'X', type: 'stats', items: [{ label: 'A', value: '1' }] },
    { id: 'x', label: 'Y', type: 'note', text: 'duplicate' },
  ] }).join('\n'), /duplicate widget id/);
});
