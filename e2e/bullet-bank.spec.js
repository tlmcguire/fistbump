const { test, expect } = require('./fixtures');

// Item 96: the master bullet bank. Bullets are saved from the Resume view (typed in, or one line of a role) and
// from an accepted suggestion in the Tailor; the Tailor offers them ranked for the open job, and Insert adds one as
// a pending suggestion of the round, reviewed like any other change.
test('the bullet bank saves bullets and offers them when tailoring', async ({ window }) => {
  await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    await api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01',
      skills: ['sql', 'kubernetes'], description: '- Ran Kubernetes clusters for the survey team\n- Wrote SQL reports for the finance team' });
  });

  // ---- the manager in the Resume view ----
  await window.evaluate(() => { window.App.go('resume'); });
  await expect(window.locator('#resume-bank-h')).toHaveText('Bullet bank');
  await window.getByRole('button', { name: 'Add bullet' }).click();
  await window.locator('.bank-adding .bank-text').fill('Led a Go migration that cut deploy time by 60%');
  // the skill dictionary reads the skills out of the text; the person can still change them
  await expect(window.locator('.bank-adding .bank-skills')).toHaveValue(/\bgo\b/i);
  await window.getByRole('button', { name: 'Add to bullet bank' }).click();
  await expect(window.locator('.bank-item')).toHaveCount(1);
  await expect(window.locator('.bank-item')).toContainText('Typed in · used 0 times');

  // one line of a role goes in from the role's own card
  await window.getByRole('button', { name: /Save to bullet bank: Wrote SQL reports/ }).click();
  await expect(window.locator('.entry .bank-skills')).toHaveValue(/sql/i);
  await window.locator('.entry .bank-form button[type="submit"]').click();
  await expect(window.locator('.entry .bank-saved')).toBeVisible();
  await expect(window.locator('.bank-item')).toHaveCount(2);

  // filter by skill
  await window.locator('.bank-skill-filter').selectOption('go');
  await expect(window.locator('.bank-item')).toHaveCount(1);
  await expect(window.locator('.bank-item')).toContainText('Led a Go migration');
  await window.locator('.bank-skill-filter').selectOption('');
  await expect(window.locator('.bank-item')).toHaveCount(2);

  // ---- the Tailor ----
  const { jobId, revId } = await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Platform Engineer', company_name: 'Acme',
      raw_text: 'Platform Engineer\n\nRequirements:\n- Experience with Go\n- Experience with SQL\n- Experience with Kubernetes\n' });
    const rev = await window.api.revisions.create({ job_id: job.id, engine: 'rules' });
    return { jobId: job.id, revId: rev.id };
  });
  await expect.poll(async () => (await window.evaluate(id => window.api.revisions.get(id), revId)).status, { timeout: 20_000 }).toBe('done');
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id, { back: { label: 'Find', go() {} } })), jobId);

  const panel = window.locator('.t3-bank-panel');
  await expect(panel).toBeVisible({ timeout: 15_000 });
  await panel.locator('summary').click();
  const goRow = panel.locator('.bank-match', { hasText: 'Led a Go migration' });
  await expect(goRow).toBeVisible();
  await expect(goRow.locator('.bank-why')).toContainText(/go/i);
  // a bullet already in the resume cannot be inserted twice
  const sqlRow = panel.locator('.bank-match', { hasText: 'Wrote SQL reports' });
  await expect(sqlRow).toContainText('Already on your resume');
  await expect(sqlRow.getByRole('button', { name: /^Insert/ })).toBeDisabled();

  const before = await window.locator('.t3-note').count();
  await goRow.getByRole('button', { name: /^Insert/ }).click();
  // the bullet arrives as one more pending change, with its reason, and the round counts it
  const reason = window.locator('.t3-note', { hasText: 'From your bullet bank' });
  await expect(reason).toHaveCount(1, { timeout: 10_000 });
  await reason.evaluate(node => { node.dataset.e2e = 'bank'; }); // the reason is hidden once the change is decided
  const added = window.locator('.t3-note[data-e2e="bank"]');
  await expect(window.locator('.t3-note')).toHaveCount(before + 1);
  await expect(added).toHaveAttribute('data-state', 'pending');
  await expect(window.locator('.t3-sheet')).toContainText('Led a Go migration that cut deploy time by 60%');

  // the use is counted, and accepting it saves nothing new by itself
  const uses = await window.evaluate(async () => (await window.api.bullets.list({ skill: 'go' }))[0].uses);
  expect(uses).toBe(1);
  await added.getByRole('button', { name: /^Accept/ }).click();
  await expect(added).toHaveAttribute('data-state', 'accepted');

  // an accepted change can be saved to the bank; one already there says so
  await added.getByRole('button', { name: 'Save to bullet bank' }).click();
  await added.locator('.bank-form button[type="submit"]').click();
  await expect(added.locator('.bank-error')).toContainText('already in your bank');
  expect(await window.evaluate(async () => (await window.api.bullets.list()).length)).toBe(2);

  // it is an ordinary suggestion: once everything is decided it builds into the tailored resume
  const rev = await window.evaluate(id => window.api.revisions.get(id), revId);
  for (const s of rev.suggestions.filter(s => s.state === 'pending')) await window.evaluate(([r, i]) => window.api.suggestions.reject(r, i), [revId, s.id]);
  const tailored = await window.evaluate(id => window.api.tailored.create(id), revId);
  expect(tailored.content).toContain('Led a Go migration that cut deploy time by 60%');
});
