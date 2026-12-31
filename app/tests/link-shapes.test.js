// Unit tests for the job link helpers extracted from job-parser.js (round 5 module diet):
// link-shapes.js must behave exactly as the inline copies did.
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

// A stand-in for js/posting-input.js: it links what already is a link.
function load() {
  const window = {
    PostingInput: {
      link: value => {
        const t = String(value || '').trim();
        return /^https?:\/\//i.test(t) ? t : '';
      },
    },
  };
  const sandbox = { window, URL };
  vm.createContext(sandbox);
  vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'renderer', 'views', 'job-parser', 'link-shapes.js'), 'utf8'), sandbox);
  return window.JobLinkShapes;
}

test('direct ATS links are recognized, external and junk links are not', () => {
  const shapes = load();
  assert.ok(shapes.isDirectATSLink('https://boards.greenhouse.io/acme/jobs/123'));
  assert.ok(shapes.isDirectATSLink('boards.greenhouse.io/acme/jobs/123')); // a bare host normalizes
  assert.ok(shapes.isDirectATSLink('https://jobs.lever.co/acme/abc123def456'));
  assert.ok(shapes.isDirectATSLink('https://jobs.ashbyhq.com/acme/jobabc123'));
  assert.ok(!shapes.isDirectATSLink('https://www.linkedin.com/jobs/view/1'));
  assert.ok(!shapes.isDirectATSLink('https://boards.greenhouse.io/acme/jobs/123/extra'));
  assert.ok(!shapes.isDirectATSLink('not a link'));
  assert.ok(!shapes.isDirectATSLink(''));
});

test('normalizeJobLink and looksLikeJobLink agree with the old inline behaviour', () => {
  const shapes = load();
  assert.equal(shapes.normalizeJobLink('boards.greenhouse.io/acme/jobs/1'), 'https://boards.greenhouse.io/acme/jobs/1');
  assert.equal(shapes.normalizeJobLink('https://x.io/a'), 'https://x.io/a');
  assert.ok(shapes.looksLikeJobLink('https://x.io/a'));
  assert.ok(!shapes.looksLikeJobLink('SQL engineer'));
});

test('siteNameFromURL names the known boards and falls back to the host', () => {
  const shapes = load();
  assert.equal(shapes.siteNameFromURL('https://linkedin.com/jobs/1'), 'LinkedIn');
  assert.equal(shapes.siteNameFromURL('https://jobs.workday.com/x'), 'Workday');
  assert.equal(shapes.siteNameFromURL('https://example.com/jobs'), 'example.com');
  assert.equal(shapes.siteNameFromURL(''), '');
});
