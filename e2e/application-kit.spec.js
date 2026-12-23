const { test, expect } = require('./fixtures');
const fs = require('node:fs');
const zlib = require('node:zlib');

// Item 90: one click saves a ZIP with the resume, cover letter, posting snapshot and notes.
// The harness stands in for the desktop save dialog and writes the file under the data folder.

// Reads a ZIP's entries from its central directory (stored or deflated), without a dependency.
const readZip = file => {
  const buf = fs.readFileSync(file);
  let end = buf.length - 22;
  while (end >= 0 && buf.readUInt32LE(end) !== 0x06054b50) end--;
  if (end < 0) throw new Error('not a zip');
  const count = buf.readUInt16LE(end + 10);
  let p = buf.readUInt32LE(end + 16);
  const out = {};
  for (let i = 0; i < count; i++) {
    const method = buf.readUInt16LE(p + 10), size = buf.readUInt32LE(p + 20);
    const nameLen = buf.readUInt16LE(p + 28), extraLen = buf.readUInt16LE(p + 30), commentLen = buf.readUInt16LE(p + 32);
    const local = buf.readUInt32LE(p + 42);
    const name = buf.toString('utf8', p + 46, p + 46 + nameLen);
    const start = local + 30 + buf.readUInt16LE(local + 26) + buf.readUInt16LE(local + 28);
    const raw = buf.subarray(start, start + size);
    out[name] = (method === 8 ? zlib.inflateRawSync(raw) : raw).toString('utf8');
    p += 46 + nameLen + extraLen + commentLen;
  }
  return out;
};

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: 'Acme', listing_url: 'https://acme.example/jobs/9', raw_text: 'Build dashboards. SQL required.' });
  await window.api.drafts.create(job.id, { kind: 'cover_letter' });
  const app = await window.api.applications.create({ job_id: job.id, notes: 'Referred by Sam' });
  return { appId: app.id, jobId: job.id };
});

test('the kit holds the resume, cover letter, posting and notes', async ({ window }) => {
  const { appId, jobId } = await seed(window);
  const letter = await window.evaluate(async id => {
    const list = await window.api.drafts.list(id);
    return list.filter(d => d.kind === 'cover_letter').pop().content;
  }, jobId);
  const result = await window.evaluate(id => window.api.applications.exportKit(id), appId);
  expect(result.saved).toBe(true);
  expect(result.nosniff).toBe('nosniff');
  expect(result.disposition).toContain('attachment');

  const files = readZip(result.path);
  const names = Object.keys(files).map(n => n.split('/').pop());
  expect(names).toEqual(['resume.pdf', 'resume.txt', 'cover-letter.txt', 'posting.txt', 'notes.md', 'README.txt']);
  const get = name => files[Object.keys(files).find(n => n.endsWith('/' + name))];
  expect(letter.trim().length).toBeGreaterThan(0);
  expect(get('cover-letter.txt').trim()).toBe(letter.trim());
  expect(get('posting.txt')).toContain('https://acme.example/jobs/9');
  expect(get('posting.txt')).toContain('Build dashboards.');
  expect(get('notes.md')).toContain('Referred by Sam');
  expect(get('resume.pdf').startsWith('%PDF')).toBe(true);

  const events = await window.evaluate(id => window.api.applications.events(id), appId);
  expect(events.map(e => e.kind)).toContain('kit_exported');
});

test('the Tracker row downloads the kit and says where it went', async ({ window }) => {
  const { appId } = await seed(window);
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector(`tr[data-id="${appId}"]`);
  await window.locator(`tr[data-id="${appId}"] button[aria-label^="Download application kit"]`).click();
  await expect(window.locator('.resume-status[role="status"]').first()).toContainText('Application kit saved to');
});

test('an unknown application is a not-found error', async ({ window }) => {
  const result = await window.evaluate(() => window.api.applications.exportKit(99999));
  expect(result.error?.code).toBe('not_found');
});
