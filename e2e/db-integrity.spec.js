const { test, expect } = require('./fixtures');

// Item 70: the database integrity check in Settings > Data and privacy. Checking only reads; a
// problem with a safe repair has a Repair button that asks first, and the backend saves a full
// copy of the database before it changes anything.

test('the integrity check finds drafts of a deleted job and repairs them after asking', async ({ window }) => {
  await window.locator('#tab-settings').click();
  await expect(window.locator('#settings-pane')).toBeVisible();
  await window.getByRole('link', { name: 'Data and privacy' }).click();

  const section = window.locator('section[aria-labelledby="set-integrity"]');
  await expect(section.getByRole('heading', { name: 'Database health' })).toBeVisible();

  // A fresh database is sound.
  await section.getByRole('button', { name: 'Check now' }).click();
  await expect(window.locator('#integrity-status')).toHaveText('The database is sound.');
  await expect(window.locator('#integrity-last')).toContainText('No problems found.');
  await expect(window.locator('#integrity-problems')).toBeHidden();

  // Deleting a job leaves its drafts behind: application_drafts has no foreign key.
  await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'manual', company_name: 'Acme', position_title: 'Analyst' });
    await window.api.drafts.create(job.id, { kind: 'qa', prompt: 'Why us?', content: 'Because.' });
    await window.api.jobs.delete(job.id);
  });

  await section.getByRole('button', { name: 'Check now' }).click();
  await expect(window.locator('#integrity-last')).toContainText('1 problem found.');
  const problem = window.locator('.integrity-problem[data-problem="orphan_drafts"]');
  await expect(problem).toContainText('Drafts of deleted jobs');
  await expect(problem).toContainText('Worth fixing');
  await expect(problem).toContainText('Affects 1 row.');

  // Cancelling the confirmation changes nothing.
  await problem.getByRole('button', { name: 'Repair: Drafts of deleted jobs' }).click();
  const dialog = window.getByRole('dialog', { name: 'Drafts of deleted jobs' });
  await expect(dialog).toContainText('saves a full copy of the database first');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(problem).toBeVisible();
  expect((await window.evaluate(() => window.api.integrity.status())).backups).toHaveLength(0);

  // Confirming takes a backup, repairs, and checks again.
  await problem.getByRole('button', { name: 'Repair: Drafts of deleted jobs' }).click();
  await dialog.getByRole('button', { name: 'Repair' }).click();
  await expect(window.locator('#integrity-status')).toContainText('Repaired. A safety copy was saved to');
  await expect(window.locator('#integrity-status')).toContainText('before-repair-');
  await expect(problem).toHaveCount(0);
  await expect(window.locator('#integrity-last')).toContainText('No problems found.');

  const state = await window.evaluate(() => window.api.integrity.status());
  expect(state.backups).toHaveLength(1);
  expect(state.report.ok).toBe(true);
  expect(state.next_check_at).toBeTruthy();
});

test('a repair without confirm is refused by the backend', async ({ window }) => {
  const result = await window.evaluate(() => window.api.integrity.repair({ problem_id: 'orphan_drafts' }));
  expect(result.error.code).toBe('validation_failed');
});
