const { test, expect } = require('./fixtures');

// Item 129: an outcome journal per interview on the job page, lessons quoted in the next prep sheet.
test('journal an interview outcome from the job page', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    const app = await window.api.applications.create({ job_id: job.id, status: 'Interviewing' });
    await window.api.events.create({ job_id: job.id, kind: 'interview', title: 'Panel round',
      starts_at: '2026-12-01T10:00:00Z', ends_at: '2026-12-01T11:00:00Z' });
    return { job: job.id, app: app.id };
  });
  await window.evaluate(id => window.JobPage.open(id), ids.job);
  const section = window.locator('section[aria-labelledby="job3-journal-h"]');
  await expect(section).toBeVisible();
  await section.getByLabel('Feedback received').fill('Panel liked the design');
  await section.getByLabel('Lessons for next time').fill('Prepare a STAR story for trade-offs');
  await section.getByRole('button', { name: 'Save journal entry' }).click();
  await expect(section.locator('.job3-reflect-card')).toContainText('Panel liked the design');
  await expect(section.locator('.job3-reflect-card')).toContainText('Prepare a STAR story for trade-offs');

  const draft = await window.evaluate(async id => (await window.api.drafts.create(id, { kind: 'interview_prep', generate: true, mode: 'rules' })).content, ids.job);
  expect(draft).toContain('Lessons From Past Interviews');
  expect(draft).toContain('Lesson: Prepare a STAR story for trade-offs');
});
