const { test, expect } = require('./fixtures');

// Item 50: the company drawer's dossier shows every application with its stage, the stage moves and
// interview reflections; it opens from the job page too.
test('dossier lists applications, moves and reflections, and opens from the job page', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const make = async (title, status) => {
      const job = await window.api.jobs.create({ source: 'manual', position_title: title, company_name: 'Acme' });
      const app = await window.api.applications.create({ job_id: job.id, status: 'Applied' });
      if (status !== 'Applied') await window.api.applications.update(app.id, { status });
      return { job: job.id, app: app.id };
    };
    const a = await make('Backend Engineer', 'Interviewing');
    await make('Platform Engineer', 'Rejected');
    const ev = await window.api.events.create({ job_id: a.job, kind: 'interview', title: 'Panel round',
      starts_at: '2026-12-01T10:00:00Z', ends_at: '2026-12-01T11:00:00Z' });
    await window.api.reflections.create(a.app, { event_id: ev.id, rating: 4, study: 'Caching' });
    return a;
  });

  await window.evaluate(id => window.JobPage.open(id), ids.job);
  await window.locator('.job3-more summary').click();
  await window.getByRole('button', { name: 'Company dossier' }).click();

  const dossier = window.locator('.company-dossier');
  await expect(dossier).toBeVisible();
  await expect(dossier).toContainText('2 applications');
  await expect(dossier).toContainText('Backend Engineer');
  await expect(dossier).toContainText('Platform Engineer');
  await expect(dossier.locator('.company-drawer-stage', { hasText: 'Interviewing' })).toBeVisible();
  await expect(dossier.locator('.company-dossier-moves').first()).toContainText('→');
  await expect(dossier).toContainText('Study: Caching');

  // each application links to its job page
  await dossier.getByRole('button', { name: 'Platform Engineer' }).click();
  await expect(window.locator('#job3-title')).toContainText('Platform Engineer');
});
