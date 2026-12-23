const { test, expect } = require('./fixtures');

// Item 92: the achievements gallery. The backend works out what is earned from existing data; Settings draws it
// as a list of badges, and one gentle toast shows the first time something new is earned. Old data is marked
// quietly on the first check, so it never fires a burst of toasts.

const openGallery = async window => {
  await window.evaluate(() => window.App.openSettings('achievements'));
  const list = window.getByRole('list', { name: 'Achievements' });
  await expect(list).toBeVisible();
  return list;
};

const seed = window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: 'Acme' });
  await window.api.applications.create({ job_id: job.id, status: 'Applied' });
});

test('a new person sees quiet locked badges with how to earn them and progress', async ({ window }) => {
  const list = await openGallery(window);
  await expect(list.locator('li')).toHaveCount(11);
  await expect(list.locator('li.earned')).toHaveCount(0);
  await expect(window.locator('#achievements-card')).toContainText('0 of 11 earned');
  const tenth = list.locator('li', { hasText: 'Ten applications' });
  await expect(tenth).toContainText('Not yet earned');
  await expect(tenth).toContainText('Send ten applications.');
  await expect(tenth).toContainText('0 of 10 applications');
  await expect(list.locator('li', { hasText: 'A busy week' })).toContainText('0 of 5 applications in one week');
  // badge art is decoration; the text carries the meaning
  expect(await list.locator('img').evaluateAll(images => images.every(img => img.getAttribute('alt') === ''))).toBe(true);
});

test('earned badges show their date and the count moves the locked ones', async ({ window }) => {
  await seed(window);
  const list = await openGallery(window);
  const sent = list.locator('li', { hasText: 'Application sent' });
  await expect(sent).toHaveClass(/earned/);
  await expect(sent).toContainText('Earned');
  await expect(list.locator('li', { hasText: 'Ten applications' })).toContainText('1 of 10 applications');
  await expect(window.locator('#achievements-card')).toContainText('1 of 11 earned');
});

test('existing data is marked quietly, then one new milestone gets one toast and never repeats', async ({ window }) => {
  await seed(window); // the first check marks this without a toast
  await expect.poll(() => window.evaluate(async () => (await window.api.settings.get())['achievements.seen']), { timeout: 15000 })
    .toEqual(expect.arrayContaining(['_init', 'first_application']));
  await expect(window.locator('.milestone')).toHaveCount(0);

  await window.evaluate(() => window.api.savedSearches.create({ name: 'Remote Go', query: { keywords: ['go'] }, seen_keys: [] }));
  await expect(window.locator('.milestone')).toContainText('A search to come back to', { timeout: 10000 });
  await expect.poll(() => window.evaluate(async () => (await window.api.settings.get())['achievements.seen'])).toContain('first_search');

  // the same milestone does not come back after a reload
  await window.locator('.milestone-x').click();
  await window.reload();
  await window.waitForTimeout(3500);
  await expect(window.locator('.milestone')).toHaveCount(0);
});
