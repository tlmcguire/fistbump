const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

// Item 72: the guard's channel is wired in all four places, and every locale has the same keys.
const root = path.join(__dirname, '..', '..');
const read = p => fs.readFileSync(path.join(root, p), 'utf8');

test('jobs:similarApplications is wired in the bridge, api wrapper, Rust routes and harness', () => {
  assert.match(read('app/renderer/js/tauri-bridge.js'), /similarApplications: \(id\) => call\('jobs:similarApplications', id\)/);
  assert.match(read('app/renderer/js/api.js'), /"similarApplications"/);
  assert.match(read('src-tauri/src/routes.rs'), /"jobs:similarApplications"/);
  assert.match(read('e2e/harness.js'), /'jobs:similarApplications'/);
});

test('the guard strings exist in es, fr and de', () => {
  for (const key of ['You applied to a similar role at {0} on {1}', 'You applied to a similar role at {0}', 'Open that application']) {
    for (const lang of ['es', 'fr', 'de']) assert.ok(read(`app/renderer/js/locales/${lang}.js`).includes(`"${key}":`), `${lang} lacks ${key}`);
  }
});
