const { test, expect } = require('./fixtures');

// Item 31: comparing two saved resume versions. The Master Resume's version list offers a
// Compare button per version; the dialog picks another saved version and renders the
// Tailor's word-level diff. Identical versions say so honestly.

test('two saved versions compare word by word, and identical ones say so', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', summary: 'Analyst.' });
    const exp = text => `## Experience\n\n### Data Analyst, Acme\n\n- ${text}\n`;
    await window.api.resumes.create({ version_label: 'Acme version', content: exp('Built pipelines') });
    await window.api.resumes.create({ version_label: 'Current', content: exp('Shipped pipelines') });
    await window.api.resumes.create({ version_label: 'Twin', content: exp('Built pipelines') });
  });

  await window.evaluate(() => { window.App.go('resume'); });
  await expect(window.locator('.versions .version')).toHaveCount(3);

  const pick = async (dialog, label) => {
    const option = dialog.locator('#compare-with option', { hasText: label });
    await dialog.locator('#compare-with').selectOption(await option.getAttribute('value'));
  };

  // A word change renders as one changed hunk with del/ins marks, like the Tailor's diff.
  await window.locator('.versions .version', { hasText: 'Current' }).locator('button', { hasText: 'Compare' }).click();
  let dialog = window.locator('dialog.compare-dialog[open]');
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText('unsaved edits in the editor are not included');
  await pick(dialog, 'Acme version');
  await expect(dialog.locator('.compare-hunk')).toHaveCount(1);
  // The clicked version is the baseline: its removed word is struck, the other's word is added.
  await expect(dialog.locator('.compare-hunk del')).toContainText('Shipped');
  await expect(dialog.locator('.compare-hunk ins')).toContainText('Built');
  await dialog.locator('.ask-actions button', { hasText: 'Close' }).click();
  await expect(window.locator('dialog.compare-dialog')).toHaveCount(0);

  // Identical versions: the honest no-changes state, not an error.
  await window.locator('.versions .version', { hasText: 'Acme version' }).locator('button', { hasText: 'Compare' }).click();
  dialog = window.locator('dialog.compare-dialog[open]');
  await pick(dialog, 'Twin');
  await expect(dialog.locator('.changes-empty')).toContainText('No changes between these versions.');
  await expect(dialog.locator('.compare-hunk')).toHaveCount(0);
});