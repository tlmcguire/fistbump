const { test, expect } = require('./fixtures');

// Item 38: full JSON export & import. Export produces one readable document with
// everything Fistbump knows; import previews a dry run first and commits atomically.
// Rows that already exist are skipped, so importing the same file twice is safe.

test('export produces the full document and import previews then skips existing rows', async ({ window }) => {
  // Seed a job so the export carries something.
  await window.evaluate(async () => {
    await window.api.jobs.create({source: 'manual', company_name: 'Acme', position_title: 'Analyst'});
  });

  // Export through the API and keep the document.
  const doc = await window.evaluate(async () => window.api.storage.exportFull());
  expect(doc.schema_version).toBe(1);
  expect(doc.data.jobs.length).toBeGreaterThanOrEqual(1);
  expect(doc.data.profile).toBeDefined();
  expect(doc.data.settings).toBeDefined();

  // The settings button produces the same document as a download.
  await window.locator('#tab-settings').click();
  await expect(window.locator('#settings-pane')).toBeVisible();
  await window.locator('#settings-search').fill('backup');
  await expect(window.locator('#full-export')).toBeVisible();
  await window.locator('#full-export').click();
  await expect(window.locator('#storage-status')).toContainText(/Exported \d+ rows/);

  // Import: the dry-run preview names the counts before anything is written.
  await window.locator('#full-import-file').setInputFiles({
    name: 'export.json',
    mimeType: 'application/json',
    buffer: Buffer.from(JSON.stringify(doc)),
  });
  const dialog = window.locator('dialog.ask[open]');
  await expect(dialog).toContainText('rows ready');
  await expect(dialog).toContainText('already exist and will be skipped');
  await dialog.locator('.ask-actions button.primary').click();
  await expect(window.locator('#storage-status')).toContainText(/Imported/);
  await expect(window.locator('#storage-status')).toContainText(/skipped/);

  // The seeded job survived the import untouched.
  const jobs = await window.evaluate(async () => window.api.jobs.list('', {archived: 'include'}));
  expect(jobs.some(j => j.company_name === 'Acme')).toBe(true);
});