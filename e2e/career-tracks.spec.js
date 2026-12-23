const { test, expect } = require('./fixtures');

// Item 52: career tracks scope saved versions, the Tailor base list and the Library.
test('a new track scopes versions, the library and the tailoring base', async ({ window }) => {
  const jobs = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    await window.api.resumes.create({ version_label: 'Original master', from_master: true });
    const a = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    const b = await window.api.jobs.create({ source: 'manual', position_title: 'Platform Lead', company_name: 'Bloom' });
    await window.api.tailored.createBlank(a.id, null);
    return { a: a.id, b: b.id };
  });

  // create a track from the Resume view's picker
  await window.evaluate(() => window.App.go('resume'));
  const picker = window.locator('.tracks').first();
  await picker.getByRole('button', { name: 'New track' }).click();
  await picker.getByLabel('Track name').fill('Platform lead');
  await picker.getByRole('button', { name: 'Save' }).click();
  await expect(picker.locator('.tracks-say')).toContainText('Created');
  await expect(picker.getByLabel('Career track')).toContainText('Platform lead');

  // the Resume view lists only that track's versions: its own master, not the original
  const versions = window.locator('ul.versions');
  await expect(versions).toContainText('Platform lead master');
  await expect(versions).not.toContainText('Original master');

  // tailor inside the track: the library for this track starts empty, then shows the new one
  const trackResume = await window.evaluate(async () => (await window.api.resumes.list(await window.Tracks.active()))[0].id);
  await window.evaluate(async ({ b, base }) => { await window.api.tailored.createBlank(b, base); }, { b: jobs.b, base: trackResume });
  const lib = await window.evaluate(async () => (await window.api.tailored.library('', await window.Tracks.active())).map(e => e.position_title));
  expect(lib).toEqual(['Platform Lead']);
  const all = await window.evaluate(async () => (await window.api.tailored.library('')).map(e => e.position_title).sort());
  expect(all).toEqual(['Backend Engineer', 'Platform Lead']);

  // back to the default track: the original history is untouched
  await picker.getByLabel('Career track').selectOption({ label: 'Main (1)' });
  await expect(versions).toContainText('Original master');
});
