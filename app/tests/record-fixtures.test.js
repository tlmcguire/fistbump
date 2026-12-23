const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const { fixtureName } = require('../../scripts/record-fixtures.js');

// The recorder and the Go replayer name fixture files with the same rule (replay.FileName).
test('fixtureName follows the same rule as the Go replayer', () => {
  assert.strictEqual(fixtureName('https://Boards-API.greenhouse.io/v1/boards/stripe/jobs'), 'boards-api.greenhouse.io/_v1_boards_stripe_jobs.fixture');
  assert.strictEqual(fixtureName('https://api.lever.co/v0/postings/x?mode=json'), 'api.lever.co/_v0_postings_x_mode_json.fixture');
});

test('every recorded or hand-built manifest entry with a fixed address has its file', () => {
  const dir = path.join(__dirname, '..', '..', 'backend', 'internal', 'connectors', 'replay');
  const manifest = JSON.parse(fs.readFileSync(path.join(dir, 'manifest.json'), 'utf8'));
  for (const f of manifest.fixtures.filter((x) => x.url)) {
    assert.ok(fs.existsSync(path.join(dir, 'testdata', fixtureName(f.url))), `${f.id} has no fixture file`);
  }
});
