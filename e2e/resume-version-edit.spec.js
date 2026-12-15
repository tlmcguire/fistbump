const { test, expect } = require('./fixtures');

// The Edit button on a saved version brings its text back through the import
// editor in Your resume: the parsed draft is reviewed in the same forms as the
// builder, changes apply to the master resume, and the saved version itself is
// never modified.

test('Edit opens the import editor and applying changes the master, not the version', async ({ window }) => {
  const versionId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Lovelace', home_location: 'Charleston, SC', summary: 'Analyst.' });
    await window.api.resume.createExperience({ company_name: 'Acme', job_title: 'Analyst', start_date: '2020-01', description: '- Built dashboards' });
    const saved = await window.api.resumes.create({ version_label: 'Nov', from_master: true });
    return saved.id;
  });

  await window.evaluate(() => { window.App.go('resume'); });
  const versionRow = window.locator('.version', { hasText: 'Nov' });
  await expect(versionRow).toBeVisible();
  await versionRow.locator('button', { hasText: 'Edit' }).click();

  // The import editor opens with the version's parsed content.
  const review = window.locator('section.import-review');
  await expect(review).toBeVisible();
  await expect(window.locator('#resume-import-h')).toHaveText('Review import');
  const nameInput = window.locator('input[id*="import-profile-"][id$="-full_name"]');
  await expect(nameInput).toHaveValue('Ada Lovelace');
  await expect(review).toContainText('Experience');

  // Change the name, replace the entries, and apply: the master takes the change.
  await nameInput.fill('Ada L.');
  await window.locator('section.import-review label', { hasText: 'Replace my current entries' }).locator('input').check();
  await window.locator('section.import-review button.primary', { hasText: 'Apply' }).click();
  await expect(window.locator('#resume-import-h')).toBeHidden();

  const master = await window.evaluate(async () => window.api.resume.get());
  expect(master.profile.full_name).toBe('Ada L.');
  expect(master.experiences).toHaveLength(1);
  expect(master.experiences[0].company_name).toBe('Acme');

  // The saved version is untouched: it still holds the original text.
  const version = await window.evaluate(async id => window.api.resumes.get(id), versionId);
  expect(version.version_label).toBe('Nov');
  expect(version.content).toContain('Ada Lovelace');
});