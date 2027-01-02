const { test, expect } = require('./fixtures');
const fs = require('node:fs');

// The local backup file is sealed with a passphrase the person picks: the file holds no readable
// words at rest, a wrong passphrase is refused, and the right one restores. An older unencrypted
// backup still restores, with a note saying it was not sealed.
test('backup exports sealed, refuses a wrong passphrase, and restores with the right one', async ({ window }) => {
  await window.evaluate(async () => {
    await window.FistBumpAPI.resume.putProfile({ full_name: 'Ada Lovelace', summary: 'Analyst.' });
    await window.FistBumpAPI.jobs.create({ source: 'pasted', position_title: 'Sealed Backup Canary', company_name: 'Tidewater', location: 'Remote', work_mode: 'Remote', raw_text: 'Role\n\n- SQL' });
  });
  await window.evaluate(() => window.App.openSettings('data'));
  await window.waitForSelector('#backup-export');

  //no passphrase, no export
  await window.locator('#backup-export').click();
  await expect(window.locator('#storage-status')).toContainText('at least 8 characters');

  //with one, the downloaded file carries no readable words from the database
  await window.locator('#backup-pass').fill('correct horse battery');
  const [download] = await Promise.all([
    window.waitForEvent('download'),
    window.locator('#backup-export').click(),
  ]);
  const path = await download.path();
  const raw = fs.readFileSync(path, 'utf8');
  expect(JSON.parse(raw).schema).toBe('fistbump-backup-v2');
  expect(raw).not.toContain('Sealed Backup Canary');
  expect(raw).not.toContain('Ada Lovelace');
  await expect(window.locator('#storage-status')).toContainText('Encrypted backup exported');

  //a wrong passphrase is refused
  await window.locator('#backup-pass').fill('wrong passphrase here');
  await window.locator('#backup-file').setInputFiles(path);
  await expect(window.locator('#storage-status')).toContainText('or the passphrase is wrong');

  //the right one restores (after confirming the merge)
  await window.locator('#backup-pass').fill('correct horse battery');
  await window.locator('#backup-file').setInputFiles(path);
  const confirm = window.locator('dialog.ask[open]');
  await expect(confirm).toContainText('Restore this backup?');
  await confirm.locator('.ask-actions button.primary').click();
  await expect(window.locator('#storage-status')).toContainText('Backup restored');
});
