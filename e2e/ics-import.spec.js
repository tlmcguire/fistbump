const { test, expect } = require('./fixtures');

// Item 77: calendar invite (.ics) import. A dropped .ics opens a review dialog; each event is
// matched, created or skipped by the person; a re-import of the same UID updates, never duplicates.

const stamp = d => d.toISOString().replace(/[-:]/g, '').replace(/\.\d+Z$/, 'Z');

const invite = (when, title) => [
  'BEGIN:VCALENDAR', 'VERSION:2.0',
  'BEGIN:VEVENT', 'UID:e2e-acme-1@example.com', `SUMMARY:${title}`,
  `DTSTART:${stamp(when)}`, `DTEND:${stamp(new Date(when.getTime() + 3600_000))}`,
  'LOCATION:Zoom', 'DESCRIPTION:Bring a laptop\\, please.', 'END:VEVENT',
  'BEGIN:VEVENT', 'UID:e2e-globex-1@example.com', 'SUMMARY:Onsite at Globex Corp',
  `DTSTART:${stamp(new Date(when.getTime() + 86400_000))}`, 'END:VEVENT',
  'END:VCALENDAR', '',
].join('\r\n');

const dropIcs = (window, text) => window.evaluate(t => {
  const data = new DataTransfer();
  data.items.add(new File([t], 'invite.ics', { type: 'text/calendar' }));
  document.querySelector('#view-home').dispatchEvent(new DragEvent('drop', { dataTransfer: data, bubbles: true, cancelable: true }));
}, text);

test('a dropped .ics is reviewed, matched, applied and re-imported without duplicates', async ({ window }) => {
  // The veil names what dropping a calendar file does.
  const veil = await window.evaluate(() => {
    const dt = new DataTransfer();
    dt.items.add(new File(['x'], 'invite.ics', { type: 'text/calendar' }));
    document.body.dispatchEvent(new DragEvent('dragenter', { bubbles: true, cancelable: true, dataTransfer: dt }));
    return document.querySelector('.drop-veil')?.textContent || null;
  });
  expect(veil).toBe('Drop to import a calendar invite');
  await window.evaluate(() => window.dispatchEvent(new Event('blur')));

  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor' });
    await window.api.applications.importCSV({ csv: 'Company,Position,Status\nAcme Robotics,Backend Engineer,Applied\n' });
  });

  const when = new Date(Date.now() + 3 * 86400_000);
  when.setUTCMinutes(0, 0, 0);
  await dropIcs(window, invite(when, 'Interview with Acme Robotics'));

  const dialog = window.locator('dialog.ics-import');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('.ics-import-row')).toHaveCount(2);
  // Acme matches the existing application; Globex has none, so it is a new application to confirm.
  const acme = dialog.locator('.ics-import-row').nth(0);
  const globex = dialog.locator('.ics-import-row').nth(1);
  await expect(acme.locator('select')).toHaveValue(/^app:\d+$/);
  await expect(globex.locator('select')).toHaveValue('create');
  await expect(globex.locator('input[aria-label="Company"]')).toHaveValue('Globex Corp');
  await globex.locator('input[aria-label="Role"]').fill('Platform Engineer');
  await dialog.getByRole('button', { name: 'Import 2 events' }).click();
  await expect(dialog).toContainText('Done.');
  await dialog.getByRole('button', { name: 'Close' }).click();

  const state = await window.evaluate(async () => ({
    events: await window.api.events.list({}),
    apps: await window.api.applications.list({}),
  }));
  expect(state.events.filter(e => /Acme|Globex/.test(e.title))).toHaveLength(2);
  expect(state.apps.some(a => a.company_name === 'Globex Corp' && a.position_title === 'Platform Engineer' && a.status === 'Interviewing')).toBe(true);
  const acmeApp = state.apps.find(a => a.company_name === 'Acme Robotics');
  const log = await window.evaluate(id => window.api.applications.events(id), acmeApp.id);
  expect(log.some(e => e.kind === 'calendar')).toBe(true);

  // Re-import with a new title: the review flags the UID and the calendar still holds one event per UID.
  await dropIcs(window, invite(when, 'Final interview with Acme Robotics'));
  await expect(dialog.locator('.ics-import-tag', { hasText: 'Already imported' })).toHaveCount(2);
  await dialog.getByRole('button', { name: 'Import 2 events' }).click();
  await expect(dialog).toContainText('Done.');
  await dialog.getByRole('button', { name: 'Close' }).click();
  const after = await window.evaluate(() => window.api.events.list({}));
  const mine = after.filter(e => /Acme|Globex/.test(e.title));
  expect(mine).toHaveLength(2);
  expect(mine.some(e => e.title === 'Final interview with Acme Robotics')).toBe(true);
});

test('the Tracker button opens the importer and a non-calendar file is explained', async ({ window }) => {
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('.tr3-tool', { timeout: 15_000 });
  await window.locator('button:has-text("Import calendar invite")').click();
  const dialog = window.locator('dialog.ics-import');
  await expect(dialog).toBeVisible();
  await dialog.locator('input[type="file"]').setInputFiles({ name: 'notes.ics', mimeType: 'text/calendar', buffer: Buffer.from('hello') });
  await expect(dialog.locator('[role="status"]').first()).toContainText('calendar');
  await expect(dialog.locator('.ics-import-row')).toHaveCount(0);
});
