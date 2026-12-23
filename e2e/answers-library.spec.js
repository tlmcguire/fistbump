const { test, expect } = require('./fixtures');

// Item 54: saved answers are managed in Settings, versioned on edit, and offered to matching draft questions.
test('answers library: add, edit into a new version, and reuse in a draft', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('data'));
  const card = window.locator('#answers-settings');
  await card.getByRole('button', { name: 'Add answer' }).click();
  await card.getByLabel('Question').fill('Do you need visa sponsorship?');
  await card.getByLabel('Tags').fill('visa, legal');
  await card.getByLabel('Answer').fill('No, I am a citizen.');
  await card.getByRole('button', { name: 'Save answer' }).click();
  await expect(card.locator('.answers-card')).toContainText('No, I am a citizen.');

  await card.getByRole('button', { name: 'Edit' }).click();
  await card.getByLabel('Answer').fill('No. I am a US citizen.');
  await card.getByRole('button', { name: 'Save as new version' }).click();
  await expect(card.locator('.setting-status')).toContainText('version 2');
  await card.locator('.answers-history summary').click();
  await expect(card.locator('.answers-versions')).toContainText('No, I am a citizen.');

  const draft = await window.evaluate(async () => {
    const job = await window.FistBumpAPI.jobs.create({ source: 'manual', position_title: 'Engineer', company_name: 'Acme' });
    return window.FistBumpAPI.drafts.create(job.id, { kind: 'qa', prompt: 'Will you need visa sponsorship?', generate: true });
  });
  expect(draft.engine).toBe('answers');
  expect(draft.content).toContain('US citizen');
});
