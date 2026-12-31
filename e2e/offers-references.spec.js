const { test, expect } = require('./fixtures');

// Items 111 and 112: references on the job page, offer deadlines and the
// negotiation sheet in the tracker.
test('add a reference and set an offer deadline with a negotiation sheet', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', pay_max: 120000 });
    const app = await window.api.applications.create({ job_id: job.id, status: 'Offered' });
    return { job: job.id, app: app.id };
  });
  await window.evaluate(id => window.JobPage.open(id), ids.job);
  const refs = window.locator('section[aria-labelledby="job3-references-h"]');
  await expect(refs).toBeVisible();
  await refs.getByLabel('Reference name').fill('Rae Lin');
  await refs.getByRole('button', { name: 'Add reference' }).click();
  await expect(refs.locator('.job3-reflect-card')).toContainText('Rae Lin');

  await window.evaluate(() => window.App.go('tracker'));
  const offers = window.locator('.tr3-offers');
  await expect(offers).toContainText('Acme — Backend Engineer');
  // The deadline is computed at runtime. A hardcoded date ages into the past and flips the
  // countdown — this suite broke in CI exactly that way on 2026-12-31. The renderer and the
  // backend share one clock, so "today + 5 days" is always "5 days left" wherever it runs.
  const later = new Date(Date.now() + 5 * 86_400_000);
  const deadline = `${later.getFullYear()}-${String(later.getMonth() + 1).padStart(2, "0")}-${String(later.getDate()).padStart(2, "0")}`;
  const deadlineInput = offers.getByLabel('Decision deadline for Acme');
  await deadlineInput.fill(deadline);
  await expect(deadlineInput).toHaveValue(deadline);
  await expect(offers).toContainText('days left');
  await offers.getByRole('button', { name: 'Negotiation sheet' }).click();
  await expect(offers.locator('.tr3-negotiation')).toContainText('132000');
});
