const { test, expect } = require('./fixtures');
const { spawn } = require('node:child_process');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const hostArch = require('../scripts/host-arch');

// Item 36: CSV import. The tracker previews every row with its state before writing, skips
// duplicates by default, and a Fistbump export re-imports into a fresh database unchanged.

const iso = d => d.toISOString().slice(0, 10);

const CORE = path.join(__dirname, '..', 'bin', `${process.platform}-${hostArch()}`,
  process.platform === 'win32' ? 'fistbump-core.exe' : 'fistbump-core');

// A bare core instance, for the fresh-database half of the round trip.
function startCore(dataDir) {
  return new Promise((resolve, reject) => {
    const token = crypto.randomBytes(16).toString('hex');
    const child = spawn(CORE, ['--data-dir', dataDir], {
      env: { ...process.env, FISTBUMP_TOKEN: token },
      stdio: ['pipe', 'pipe', 'pipe'],
    });
    let buf = '';
    const timer = setTimeout(() => reject(new Error('backend did not report a port')), 10_000);
    child.stdout.on('data', chunk => {
      buf += chunk.toString();
      const m = buf.match(/^PORT=(\d+)$/m);
      if (m) { clearTimeout(timer); resolve({ child, port: Number(m[1]), token }); }
    });
    child.once('exit', code => { clearTimeout(timer); reject(new Error(`backend exited (${code})`)); });
  });
}

async function coreApi(port, token, method, route, body) {
  const res = await fetch(`http://localhost:${port}${route}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
    body,
  });
  const type = res.headers.get('content-type') || '';
  return { status: res.status, body: type.includes('json') ? await res.json() : await res.text() };
}

test('the tracker previews, commits and dedupes a CSV import', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor' });
  });
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('.tr3-tool', { timeout: 15_000 });

  const applied = iso(new Date(Date.now() - 40 * 86400000));
  const csv = [
    'Company,Position,Status,Date Applied,Notes',
    `Acme Imports,Backend Engineer,Applied,${applied},Called recruiter`,
    `Zeta Imports,Analyst,Pending,${applied},`,
    ',Missing Title,Applied,not-a-date,',
  ].join('\n');

  await window.locator('button:has-text("Import CSV")').click();
  await expect(window.locator('.tr3-import')).toBeVisible();
  await window.locator('.tr3-import input[type="file"]').setInputFiles({ name: 'imports.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });

  // Preview: two ready rows (the unknown status defaults to Saved with a warning), one invalid.
  await expect(window.locator('.tr3-import-state.ok')).toHaveCount(2);
  await expect(window.locator('.tr3-import-state.invalid')).toHaveCount(1);
  await expect(window.locator('.tr3-import-state.invalid').locator('xpath=ancestor::tr')).toContainText('not-a-date');
  await expect(window.locator('.tr3-import')).toContainText('3 rows: 2 ready, 0 duplicate, 1 invalid');

  await window.locator('button:has-text("Import 2 rows")').click();
  await expect(window.locator('tr[data-id]')).toHaveCount(2);

  // Re-importing the same file dedupes against what now exists.
  await window.locator('button:has-text("Import CSV")').click();
  await window.locator('.tr3-import input[type="file"]').setInputFiles({ name: 'imports.csv', mimeType: 'text/csv', buffer: Buffer.from(csv) });
  await expect(window.locator('.tr3-import-state.duplicate')).toHaveCount(2);
  await expect(window.locator('button:has-text("Nothing to import")')).toBeDisabled();

  // "Import anyway" commits the duplicates instead.
  await window.locator('.tr3-import-dup input').check();
  await window.locator('button:has-text("Import 2 rows")').click();
  await expect(window.locator('tr[data-id]')).toHaveCount(4);
});

test('a Fistbump export re-imports into a fresh database with matching rows', async () => {
  const dirA = fs.mkdtempSync(path.join(os.tmpdir(), 'fistbump-rt-a-'));
  const dirB = fs.mkdtempSync(path.join(os.tmpdir(), 'fistbump-rt-b-'));
  const a = await startCore(dirA);
  const b = await startCore(dirB);
  try {
    const applied = iso(new Date(Date.now() - 40 * 86400000));
    const next = iso(new Date(Date.now() - 33 * 86400000));

    await coreApi(a.port, a.token, 'PUT', '/v1/resume/profile', JSON.stringify({ full_name: 'Ada Okafor' }));
    const job = await coreApi(a.port, a.token, 'POST', '/v1/jobs', JSON.stringify({
      source: 'pasted', position_title: 'Backend Engineer', company_name: 'Acme Roundtrip',
      raw_text: 'Backend Engineer\n\nRequirements:\n- Go\n',
    }));
    expect(job.status).toBe(201);
    const app = await coreApi(a.port, a.token, 'POST', '/v1/applications', JSON.stringify({
      job_id: job.body.id, status: 'Applied', date_applied: applied, next_step_date: next, notes: 'Called recruiter',
    }));
    expect(app.status).toBe(201);

    const exp = await coreApi(a.port, a.token, 'GET', '/v1/applications/export?format=csv');
    expect(exp.status).toBe(200);

    await coreApi(b.port, b.token, 'PUT', '/v1/resume/profile', JSON.stringify({ full_name: 'Ada Okafor' }));
    const imp = await coreApi(b.port, b.token, 'POST', '/v1/applications/import', JSON.stringify({ csv: exp.body }));
    expect(imp.status).toBe(200);
    expect(imp.body.imported).toBe(1);
    expect(imp.body.invalid_skipped).toBe(0);

    const list = await coreApi(b.port, b.token, 'GET', '/v1/applications');
    expect(list.body.length).toBe(1);
    const row = list.body[0];
    expect(row.company_name).toBe('Acme Roundtrip');
    expect(row.position_title).toBe('Backend Engineer');
    expect(row.status).toBe('Applied');
    expect(row.date_applied).toBe(applied);
    expect(row.next_step_date).toBe(next);
    expect(row.notes).toBe('Called recruiter');
  } finally {
    a.child.kill();
    b.child.kill();
    fs.rmSync(dirA, { recursive: true, force: true });
    fs.rmSync(dirB, { recursive: true, force: true });
  }
});