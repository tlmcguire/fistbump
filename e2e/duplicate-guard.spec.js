const { test, expect } = require('./fixtures');

// Item 72: the duplicate-application guard. A re-posted role (new link, Sr. for Senior)
// says "You applied to a similar role at Acme" on its job page with a link to the earlier
// application; a different role at the same company says nothing. It informs, never blocks.

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
  const first = await window.api.jobs.create({ source: 'manual', company_name: 'Acme, Inc.', position_title: 'Sr. Data Engineer', listing_url: 'https://acme.example/jobs/1' });
  const app = await window.api.applications.create({ job_id: first.id, status: 'Applied', date_applied: '2026-12-03' });
  const repost = await window.api.jobs.create({ source: 'manual', company_name: 'Acme', position_title: 'Senior Data Engineer (Remote)', listing_url: 'https://acme.example/jobs/999' });
  const other = await window.api.jobs.create({ source: 'manual', company_name: 'Acme', position_title: 'Data Analyst', listing_url: 'https://acme.example/jobs/2' });
  return { appId: app.id, repostId: repost.id, otherId: other.id };
});

test('a re-posted role warns on its job page and links to the earlier application', async ({ window }) => {
  const { repostId } = await seed(window);
  await window.evaluate(id => window.JobPage.open(id), repostId);
  const note = window.locator('.job3-dupe .dupe-note');
  await expect(note).toContainText('You applied to a similar role at Acme, Inc. on Dec 3');
  await note.getByRole('button', { name: 'Open that application' }).click();
  await expect(window.locator('tr[data-id]').first()).toBeVisible();
});

test('a different role at the same company shows no warning', async ({ window }) => {
  const { otherId } = await seed(window);
  await window.evaluate(id => window.JobPage.open(id), otherId);
  await expect(window.locator('.job3-title, #job3-title')).toBeVisible();
  await expect(window.locator('.job3-dupe .dupe-note')).toHaveCount(0);
});

test('marking the re-posted role Applied is not blocked and shows a toast', async ({ window }) => {
  const { repostId } = await seed(window);
  await window.evaluate(id => window.JobPage.open(id), repostId);
  await window.locator('select.job3-stage-select').selectOption('Applied');
  await expect(window.locator('.dupe-toast')).toContainText('You applied to a similar role at Acme');
  const app = await window.evaluate(id => window.api.applications.list().then(l => l.find(a => a.job_id === id)), repostId);
  expect(app.status).toBe('Applied');
});
