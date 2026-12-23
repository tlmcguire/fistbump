const { test, expect } = require('./fixtures');

// Item 91: LinkedIn data-export import. A small synthetic zip is built here (stored entries, no
// real personal data); the dialog previews it, the person ticks sections, and only those are saved.

const CRC = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return buf => {
    let c = 0xffffffff;
    for (const b of buf) c = table[(c ^ b) & 0xff] ^ (c >>> 8);
    return (c ^ 0xffffffff) >>> 0;
  };
})();

function makeZip(entries) {
  const locals = [];
  const central = [];
  let offset = 0;
  for (const [name, text] of Object.entries(entries)) {
    const nameBuf = Buffer.from(name);
    const data = Buffer.from(text);
    const crc = CRC(data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0); local.writeUInt16LE(20, 4);
    local.writeUInt32LE(crc, 14); local.writeUInt32LE(data.length, 18); local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(nameBuf.length, 26);
    locals.push(local, nameBuf, data);
    const dir = Buffer.alloc(46);
    dir.writeUInt32LE(0x02014b50, 0); dir.writeUInt16LE(20, 4); dir.writeUInt16LE(20, 6);
    dir.writeUInt32LE(crc, 16); dir.writeUInt32LE(data.length, 20); dir.writeUInt32LE(data.length, 24);
    dir.writeUInt16LE(nameBuf.length, 28); dir.writeUInt32LE(offset, 42);
    central.push(dir, nameBuf);
    offset += 30 + nameBuf.length + data.length;
  }
  const cd = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(central.length / 2, 8); end.writeUInt16LE(central.length / 2, 10);
  end.writeUInt32LE(cd.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...locals, cd, end]);
}

const ZIP = makeZip({
  'Job Applications.csv': 'Application Date,Contact Email,Contact Phone Number,Company Name,Job Title,Job Url,Resume Name,Question And Answers\n' +
    '01/05/2022,me@example.com,555-010-2020,Northwind Traders,Support Lead,https://example.com/jobs/nw-1,Main.pdf,"Phone 555 010 2020"\n' +
    '2022-02-01,,,Contoso Labs,Data Analyst,,,\n',
  'Positions.csv': 'Company Name,Title,Description,Location,Started On,Finished On\nNorthwind Traders,Support Lead,Led a team,Remote,Jan 2020,Mar 2022\n',
  'Education.csv': 'School Name,Start Date,End Date,Notes,Degree Name,Activities\nFabrikam College,2008,2012,,"Bachelor of Arts, History",\n',
  'Skills.csv': 'Name\nNegotiation\nSpreadsheets\n',
  'Profile.csv': 'First Name,Last Name,Headline\nInvented,Person,Hello\n',
  'Connections.csv': 'First Name,Last Name\nA,B\n',
});

test('the tracker previews a LinkedIn export and imports only the ticked sections', async ({ window }) => {
  await window.evaluate(async () => { await window.api.resume.putProfile({ full_name: 'Ada Okafor' }); });
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('.tr3-tool', { timeout: 15_000 });

  await window.locator('button.tr3-tool', { hasText: 'Import from LinkedIn' }).click();
  const dialog = window.locator('dialog.li-dialog');
  await expect(dialog).toBeVisible();
  await dialog.locator('input[type="file"]').setInputFiles({ name: 'export.zip', mimeType: 'application/zip', buffer: ZIP });

  // The grouped preview: four sections, each with its own checkbox, all ticked because all have new rows.
  await expect(dialog.locator('fieldset.li-section')).toHaveCount(4);
  await expect(dialog.locator('#li-applications')).toBeChecked();
  await expect(dialog).toContainText('2 new, 0 already saved, 0 skipped');
  // Contact details never reach the screen.
  await expect(dialog).not.toContainText('me@example.com');
  await expect(dialog).not.toContainText('555');

  // Leave only the applications ticked.
  for (const key of ['positions', 'education', 'skills']) await dialog.locator(`#li-${key}`).uncheck();
  await dialog.locator('button.primary', { hasText: 'Import selected' }).click();
  await expect(dialog).toContainText('Import finished.');
  await expect(dialog).toContainText('Applications: 2 added, 0 already saved, 0 skipped');
  await dialog.locator('button.primary', { hasText: 'Done' }).click();

  await expect(window.locator('tr[data-id]')).toHaveCount(2);
  const master = await window.evaluate(() => window.api.resume.get());
  expect(master.experiences).toHaveLength(0);
  expect(master.education).toHaveLength(0);

  // A second pass: the applications are now duplicates and the resume sections add once.
  await window.locator('button.tr3-tool', { hasText: 'Import from LinkedIn' }).click();
  await window.locator('dialog.li-dialog input[type="file"]').setInputFiles({ name: 'export.zip', mimeType: 'application/zip', buffer: ZIP });
  await expect(window.locator('dialog.li-dialog #li-applications')).toBeDisabled();
  await expect(window.locator('dialog.li-dialog')).toContainText('0 new, 2 already saved, 0 skipped');
  await window.locator('dialog.li-dialog button.primary', { hasText: 'Import selected' }).click();
  await expect(window.locator('dialog.li-dialog')).toContainText('Positions: 1 added');
  await window.locator('dialog.li-dialog button.primary', { hasText: 'Done' }).click();
  await expect(window.locator('tr[data-id]')).toHaveCount(2);
  const after = await window.evaluate(() => window.api.resume.get());
  expect(after.experiences).toHaveLength(1);
  expect(after.education).toHaveLength(1);
  expect(after.skills).toEqual(expect.arrayContaining(['Negotiation', 'Spreadsheets']));
});

test('a bad archive shows a clear message and saves nothing', async ({ window }) => {
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector('.tr3-tool', { timeout: 15_000 });
  await window.locator('button.tr3-tool', { hasText: 'Import from LinkedIn' }).click();
  await window.locator('dialog.li-dialog input[type="file"]').setInputFiles({ name: 'evil.zip', mimeType: 'application/zip', buffer: makeZip({ '../escape.csv': 'a,b\n1,2\n' }) });
  await expect(window.locator('dialog.li-dialog [role="alert"]')).toContainText('not safe to read');
  await expect(window.locator('tr[data-id]')).toHaveCount(0);
});

test('the Resume view imports positions, education and skills and redraws', async ({ window }) => {
  await window.evaluate(async () => { await window.api.resume.putProfile({ full_name: 'Ada Okafor' }); });
  await window.evaluate(() => { window.App.go('resume'); });
  const open = window.locator('button', { hasText: 'Import from LinkedIn' });
  await open.waitFor({ timeout: 15_000 });
  await open.click();
  const dialog = window.locator('dialog.li-dialog');
  await dialog.locator('input[type="file"]').setInputFiles({ name: 'export.zip', mimeType: 'application/zip', buffer: ZIP });
  await dialog.locator('#li-applications').uncheck();
  await dialog.locator('button.primary', { hasText: 'Import selected' }).click();
  await expect(dialog).toContainText('Positions: 1 added');
  await dialog.locator('button.primary', { hasText: 'Done' }).click();
  await expect(window.locator('body')).toContainText('Northwind Traders');
  const master = await window.evaluate(() => window.api.resume.get());
  expect(master.experiences).toHaveLength(1);
  const apps = await window.evaluate(() => window.api.applications.list({}));
  expect(apps).toHaveLength(0);
});
