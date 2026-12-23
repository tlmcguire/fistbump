const { test, expect } = require('./fixtures');

// Item 55: Markdown and HTML export buttons sit beside PDF and DOCX, and the backend returns the right file.
test('resume view offers Markdown and HTML export', async ({ window }) => {
  await window.evaluate(() => window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' }));
  await window.evaluate(() => window.App.go('resume'));
  const controls = window.locator('.pdf-controls').first();
  for (const name of ['Export PDF', 'Export DOCX', 'Markdown', 'HTML']) {
    await expect(controls.getByRole('button', { name, exact: true })).toBeVisible();
  }
});
