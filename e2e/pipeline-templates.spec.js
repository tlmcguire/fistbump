const { test, expect } = require('./fixtures');

// Item 108: pipeline templates in the tracker. A template starts a new application
// for an untracked job at its first stage; the default sequence is unchanged.
test('create a pipeline template and apply it to a job', async ({ window }) => {
  const jobId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    return job.id;
  });
  await window.evaluate(() => window.App.go('tracker'));
  const panel = window.locator('.tr3-templates');
  await expect(panel).toBeVisible();
  await panel.getByLabel('Template name').fill('Contract roles');
  await panel.locator('.tr3-stage-checks input[value="Saved"]').check();
  await panel.locator('.tr3-stage-checks input[value="Interviewing"]').check();
  await panel.locator('.tr3-stage-checks input[value="Offered"]').check();
  await panel.getByRole('button', { name: 'Save template' }).click();
  await expect(panel).toContainText('Saved → Interviewing → Offered');

  await panel.getByLabel('Job for Contract roles').selectOption(String(jobId));
  await panel.getByRole('button', { name: 'Apply to job' }).click();
  await expect(panel).toContainText('Started Contract roles at Saved.');

  const app = await window.evaluate(id => window.api.applications.list({}).then(rows => rows.find(a => a.job_id === id)), jobId);
  expect(app.status).toBe('Saved');
  expect(app.pipeline_template_id).toBeGreaterThan(0);
});
