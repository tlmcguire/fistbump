const { test, expect } = require('./fixtures');

const rpc = (window, channel, args) => window.evaluate(([ch, a]) => fetch('/__rpc', {
  method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ channel: ch, args: a }),
}).then(r => r.json()), [channel, args]);

// Item 66: a posting with scam signs says so on the job page, naming each reason and the words that raised it.
test('the job page names scam signs; a clean job shows none', async ({ window }) => {
  const [bad, good] = await window.evaluate(async () => Promise.all([
    window.api.jobs.create({ source: 'manual', company_name: 'Quick Hire Co', position_title: 'Data Entry Clerk',
      raw_text: 'Start today, no interview required. A training fee of $60 is due before your first shift.' }),
    window.api.jobs.create({ source: 'manual', company_name: 'Acme', position_title: 'Backend Engineer',
      raw_text: 'Design and run services in Go. Salary $150,000 - $180,000.' }),
  ]));
  await window.evaluate(id => window.JobPage.open(id), bad.id);
  const note = window.getByRole('note', { name: 'Red flags in this posting' });
  await expect(note).toBeVisible();
  await expect(note).toContainText('Check before you apply');
  await expect(note).toContainText('Asks you to pay up front');
  await expect(note).toContainText('Hires without an interview');
  await expect(note.locator('q').first()).toContainText(/fee of \$60|no interview/);

  await window.evaluate(id => window.JobPage.open(id), good.id);
  await expect(window.locator('#view-job h1')).toContainText('Backend Engineer');
  await expect(window.getByRole('note', { name: 'Red flags in this posting' })).toHaveCount(0);
});

// An "AI training" gig found by search carries a neutral chip whose tooltip quotes the posting.
test('search results mark an AI training gig', async ({ window }) => {
  expect((await rpc(window, 'test:agentConnect', ['E2E flags'])).ok).toBe(true);
  const imported = await rpc(window, 'test:catalogImport', [{
    listing_url: 'https://boards.greenhouse.io/raterco/jobs/77', company_name: 'RaterCo', position_title: 'AI Trainer (Freelance)',
    location: 'Remote', work_mode: 'Remote', raw_text: 'Help train our AI by rating chatbot responses from home.',
  }]);
  expect(imported.error || null).toBe(null);
  const result = await window.evaluate(() => window.FistBumpAPI.request(() => window.api.connectors.search({ source: 'catalog', keywords: ['trainer'] })));
  const gig = (result.postings || []).find(p => p.position_title === 'AI Trainer (Freelance)');
  expect(gig.red_flags.map(f => f.code)).toEqual(['ai_training']);

  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.locator('#filters-toggle').click();
  await window.locator('#search-source').selectOption('catalog');
  await window.locator('#search-keywords').fill('trainer');
  await window.locator('#search-form button[type=submit]').click();
  const chip = window.locator('.result-flag').first();
  await expect(chip).toHaveText('AI training gig');
  await expect(chip).toHaveAttribute('title', /AI training or rating gig/);
});
