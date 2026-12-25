const { test, expect } = require('./fixtures');

// Empty-state CTAs: "n/a fit" leads to the paste tab, "No pay listed yet" opens a saved job.

test('job page n/a fit links to the paste tab', async ({ window }) => {
  const jobId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go, SQL' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied' });
    return job.id;
  });
  await window.evaluate(id => window.JobPage.open(id), jobId);
  await expect(window.locator('.job3-fit-n')).toHaveText('n/a');
  await expect(window.locator('.job3-fit-cta')).toBeVisible();
  await window.locator('.job3-fit-cta').click();
  await expect(window.locator('#paste-pane')).toBeVisible({ timeout: 5000 });
});

test('intelligence no-pay CTA opens a saved job', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go, SQL' });
    await window.api.applications.create({ job_id: job.id, status: 'Applied' });
  });
  await window.evaluate(() => window.App.go('intelligence'));
  await expect(window.locator('.int3-kpi-cta')).toBeVisible({ timeout: 5000 });
  await window.locator('.int3-kpi-cta').click();
  await expect(window.locator('.job3-fit-n')).toBeVisible({ timeout: 5000 });
});
