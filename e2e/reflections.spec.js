const { test, expect } = require('./fixtures');

// Item 49: a reflection per interview on the job page, quoted in the next prep sheet at that company.
test('reflect on an interview from the job page', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    const app = await window.api.applications.create({ job_id: job.id, status: 'Interviewing' });
    await window.api.events.create({ job_id: job.id, kind: 'interview', title: 'Panel round',
      starts_at: '2026-12-01T10:00:00Z', ends_at: '2026-12-01T11:00:00Z' });
    return { job: job.id, app: app.id };
  });
  await window.evaluate(id => window.JobPage.open(id), ids.job);
  const section = window.locator('section[aria-labelledby="job3-reflect-h"]');
  await expect(section).toBeVisible();
  await section.getByLabel('What was asked').fill('Design a rate limiter');
  await section.getByLabel('What to study').fill('Token bucket');
  await section.getByRole('button', { name: 'Save reflection' }).click();
  await expect(section.locator('.job3-reflect-card')).toContainText('Design a rate limiter');
  await expect(section.locator('.job3-reflect-card')).toContainText('Token bucket');

  // it is exported and quoted in the next prep sheet
  const draft = await window.evaluate(async id => (await window.api.drafts.create(id, { kind: 'interview_prep', generate: true, mode: 'rules' })).content, ids.job);
  expect(draft).toContain('To study: Token bucket');

  await section.getByRole('button', { name: 'Delete' }).click();
  await expect(section.locator('.job3-reflect-card')).toHaveCount(0);
});
