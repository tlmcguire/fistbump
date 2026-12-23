const { test, expect } = require('./fixtures');

// Item 25: the company view. A company name in the saved jobs list, the tracker or a
// search result opens the company drawer: identity, known boards, the user's own
// history, and a user-initiated search of that company's open roles.

// A fresh backend has no profile, and an application needs one, so the profile comes first.
const seedJob = async (window, company) => window.evaluate(async name => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', summary: 'Analyst.' });
  const job = await window.api.jobs.create({ source: 'manual', position_title: 'Data Analyst', company_name: name });
  const app = await window.api.applications.create({ job_id: job.id });
  await window.api.applications.update(app.id, { status: 'Applied' });
  return { jobId: job.id, appId: app.id };
}, company);

test('a saved job company opens the drawer with history', async ({ window }) => {
  await seedJob(window, 'Acme Data Co');

  await window.evaluate(() => { window.App.go('list'); });
  await expect(window.locator('.company-link', { hasText: 'Acme Data Co' })).toBeVisible();
  await window.locator('.company-link', { hasText: 'Acme Data Co' }).click();

  const drawer = window.locator('dialog.company-drawer[open]');
  await expect(drawer).toBeVisible();
  await expect(drawer.locator('.company-drawer-id h2')).toHaveText('Acme Data Co');
  // The open-roles block offers the search; it is user-initiated, never automatic.
  await expect(drawer.locator('button.primary')).toContainText('Find open roles at Acme Data Co');
  // History shows the saved job; the dossier above it holds the application with its stage (item 50).
  const history = drawer.locator('.company-drawer-section', { hasText: 'Your history' });
  await expect(history).toContainText('Data Analyst');
  await expect(history).toContainText('Saved jobs (1)');
  const dossier = drawer.locator('.company-dossier');
  await expect(dossier).toContainText('1 application');
  await expect(dossier).toContainText('Data Analyst');
  await expect(dossier.locator('.company-drawer-stage')).toHaveText('Applied');

  // Closing with the button works, and the drawer removes itself.
  await drawer.locator('.company-drawer-close').click();
  await expect(window.locator('dialog.company-drawer')).toHaveCount(0);
});

test('a company with no board and no history shows an honest empty state', async ({ window }) => {
  await window.evaluate(() => window.CompanyDrawer.open('Ghost Analytics'));

  const drawer = window.locator('dialog.company-drawer[open]');
  await expect(drawer).toBeVisible();
  await expect(drawer.locator('.company-drawer-id h2')).toHaveText('Ghost Analytics');
  await expect(drawer.locator('.company-drawer-empty')).toContainText('No saved jobs or applications');
  await expect(drawer.locator('.company-drawer-section', { hasText: 'Open roles' }))
    .toContainText('No board is known for this company');
  // No error, no crash: the lookup answered honestly.
  await expect(drawer.locator('.company-drawer-error')).toHaveCount(0);
});

test('a tracker row company opens the same drawer', async ({ window }) => {
  await seedJob(window, 'Bloomberry');

  await window.evaluate(() => { window.App.go('tracker'); });
  await expect(window.locator('.tr3-company .company-link', { hasText: 'Bloomberry' })).toBeVisible();
  await window.locator('.tr3-company .company-link', { hasText: 'Bloomberry' }).click();

  const drawer = window.locator('dialog.company-drawer[open]');
  await expect(drawer).toBeVisible();
  await expect(drawer.locator('.company-drawer-id h2')).toHaveText('Bloomberry');
  await expect(drawer.locator('.company-dossier')).toContainText('1 application');
});

test('a search result company opens the drawer', async ({ window }) => {
  // The boards are the internet, so the answer is staged.
  await window.evaluate(() => {
    window.api.connectors.search = () => Promise.resolve({
      postings: [{
        source: 'greenhouse', board: 'acme', external_id: '7',
        position_title: 'Data Engineer', company_name: 'Acme', location: 'Remote',
        work_mode: 'Remote', updated_at: new Date().toISOString(),
        listing_url: 'https://boards.greenhouse.io/acme/jobs/7',
        raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n',
      }],
      matched: 1, boards_searched: 1, boards_total: 1, postings_scanned: 1, errors: [],
    });
  });

  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.locator('#search-keywords').fill('data engineer');
  await window.locator('#search-keywords').press('Enter');

  await expect(window.locator('#result-list .result')).toHaveCount(1);
  await window.locator('.result .company-link', { hasText: 'Acme' }).click();

  const drawer = window.locator('dialog.company-drawer[open]');
  await expect(drawer).toBeVisible();
  await expect(drawer.locator('.company-drawer-id h2')).toHaveText('Acme');
  // No history for this company: the honest empty state, not an error.
  await expect(drawer.locator('.company-drawer-empty')).toContainText('No saved jobs or applications');
});