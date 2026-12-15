const { test, expect } = require('./fixtures');

// The read-only compare dialog the Master Resume's version list opens. The clicked version is the
// baseline: words only it has are struck, words the compared version alone has are added.

test('two saved versions can be compared in a read-only dialog', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test' });
    await window.api.resumes.create({ version_label: 'Sent to Acme', content: '# Ada Test\n\n## Summary\nData analyst with SQL.\n\n## Skills\nsql, excel' });
    await window.api.resumes.create({ version_label: 'Current', content: '# Ada Test\n\n## Summary\nData analyst with SQL and Python.\n\n## Skills\nsql, excel' });
  });
  await window.reload(); // the Resume view reads its saved versions when it opens
  await window.evaluate(() => window.App.go('resume'));
  const row = window.locator('.version', { hasText: 'Current' });
  await row.getByRole('button', { name: 'Compare' }).click();
  const dlg = window.getByRole('dialog', { name: 'Compare versions' });
  await expect(dlg.getByLabel('Compare with')).toHaveValue(/\d+/);
  await expect(dlg.locator('.compare-hunk')).toHaveCount(1);
  // The clicked version is the baseline, so the word only it carries is struck out.
  await expect(dlg.locator('.compare-hunk del')).toContainText('Python');
  await expect(dlg.locator('textarea, input:not([type="checkbox"])')).toHaveCount(0); // nothing to edit; the checkbox only reveals unchanged sections
  await window.keyboard.press('Escape');
  await expect(dlg).toHaveCount(0);
});

test('identical versions say there are no changes', async ({ window }) => {
  const text = '# Ada Test\n\n## Summary\nSame.';
  await window.evaluate(async (c) => {
    await window.api.resume.putProfile({ full_name: 'Ada Test' });
    await window.api.resumes.create({ version_label: 'One', content: c });
    await window.api.resumes.create({ version_label: 'Two', content: c });
  }, text);
  await window.reload(); // the Resume view reads its saved versions when it opens
  await window.evaluate(() => window.App.go('resume'));
  await window.locator('.version', { hasText: 'Two' }).getByRole('button', { name: 'Compare' }).click();
  const dlg = window.getByRole('dialog', { name: 'Compare versions' });
  await expect(dlg.locator('.changes-empty')).toContainText('No changes between these versions.');
  await expect(dlg.locator('.compare-hunk')).toHaveCount(0);
});

test('a version cannot be saved while an import is waiting to be applied', async ({ window }) => {
  await window.evaluate(async () => { await window.api.resume.putProfile({ full_name: 'Ada Test' }); });
  await window.reload();
  await window.evaluate(() => window.App.go('resume'));
  await window.getByRole('button', { name: 'Paste text' }).click();
  await window.getByLabel('Resume text').fill('Ada Test\nada@example.com\n\nSummary\nData analyst.\n\nSkills\nSQL, Excel');
  await window.getByRole('button', { name: 'Read text' }).click();
  await expect(window.getByRole('heading', { name: 'Review import' })).toBeVisible();
  await window.getByRole('button', { name: 'Save as version' }).click();
  await expect(window.getByText(/Finish the import first/)).toBeVisible();
  await expect(window.getByLabel('Version name')).toHaveCount(0);
});
