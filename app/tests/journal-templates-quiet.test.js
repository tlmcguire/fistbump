const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const window = {};
for (const file of ['journal.js', 'pipeline-templates.js', 'quiet-watchdog.js']) {
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../renderer/js', file), 'utf8'), { window });
}

test('journal outcomes are the five backend outcomes', () => {
  assert.deepEqual(window.Journal.outcomes.map(([v]) => v),
    ['advanced', 'rejected', 'no_response', 'withdrawn', 'other']);
  assert.equal(window.Journal.isOutcome('advanced'), true);
  assert.equal(window.Journal.isOutcome('moved_on'), false);
  assert.equal(window.Journal.label('no_response'), 'No response');
  assert.equal(window.Journal.label('unknown'), 'unknown');
});

test('pipeline templates: first stage starts an application, sequences validate', () => {
  assert.equal(window.PipelineTemplates.firstStage(['Saved', 'Interviewing', 'Offered']), 'Saved');
  assert.equal(window.PipelineTemplates.firstStage([]), null);
  assert.equal(window.PipelineTemplates.isValidSequence(['Saved', 'Applied']), true);
  assert.equal(window.PipelineTemplates.isValidSequence(['Saved', 'Saved']), false);
  assert.equal(window.PipelineTemplates.isValidSequence(['Saved', 'Woo']), false);
  assert.equal(window.PipelineTemplates.isValidSequence([]), false);
  assert.equal(window.PipelineTemplates.stagesText(['Saved', 'Applied']), 'Saved → Applied');
});

test('quiet watchdog: only quiet boards are flagged, with their age', () => {
  const entries = [
    { board: 'greenhouse:acme', quiet: true, quiet_days: 84 },
    { board: 'greenhouse:live', quiet: false, quiet_days: 3 },
    { board: 'greenhouse:ghost', quiet: true },
  ];
  assert.deepEqual(window.QuietWatchdog.flagged(entries).map(e => e.board),
    ['greenhouse:acme', 'greenhouse:ghost']);
  assert.equal(window.QuietWatchdog.describe(entries[0]), 'greenhouse:acme (84 days)');
  assert.equal(window.QuietWatchdog.describe(entries[2]), 'greenhouse:ghost (no posting seen)');
  assert.deepEqual(window.QuietWatchdog.flagged(null), []);
});
