const { test, expect } = require('./fixtures');

// Item 28: the review loop runs on the keyboard alone — J/K move, A accepts,
// R rejects, E opens the edit (keys typed inside it stay text), ? lists the
// shortcuts — and the decided states persist across a restart. The rules engine
// reorders what the resume already has, so no model is needed.
async function seedResume(window) {
  await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    // The Kubernetes line comes first so the rules engine's reorder differs from
    // the original and a suggestion is guaranteed.
    await api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01',
      skills: ['sql', 'kubernetes'], description: '- Ran Kubernetes clusters for the survey team\n- Wrote SQL reports for the finance team' });
  });
}

test('the review loop runs on the keyboard and states persist', async ({ window, page }) => {
  await seedResume(window);

  // A job and one rules round.
  const { jobId, revId } = await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Data Engineer', company_name: 'Acme',
      raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n' });
    const rev = await window.api.revisions.create({ job_id: job.id, engine: 'rules' });
    return { jobId: job.id, revId: rev.id };
  });
  await expect.poll(async () => {
    const r = await window.evaluate(id => window.api.revisions.get(id), revId);
    return r.status;
  }, { timeout: 20_000 }).toBe('done');

  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id, { back: { label: 'Find', go() {} } })), jobId);

  const cards = window.locator('.t3-note');
  await expect(cards.first()).toBeVisible({ timeout: 15_000 });
  const total = await cards.count();
  expect(total).toBeGreaterThanOrEqual(2);

  // Movement: J lands on the next card, K back on the first, both marked for
  // screen readers (aria-current) and focused.
  await page.keyboard.press('j');
  await expect(cards.nth(1)).toHaveAttribute('aria-current', 'true');
  await page.keyboard.press('k');
  await expect(cards.nth(0)).toHaveAttribute('aria-current', 'true');

  // A accepts the focused card; the loop moves on at once, so R rejects the
  // next pending card. Two decisions, counted live.
  await page.keyboard.press('a');
  await expect(window.locator('.t3-count')).toContainText(`1 of ${total} decided`);
  await expect(cards.nth(0)).toHaveAttribute('data-state', 'accepted');
  await page.keyboard.press('r');
  await expect(window.locator('.t3-count')).toContainText(`2 of ${total} decided`);

  // E opens the edit. Once every suggestion is decided the loop points at no
  // card (nothing left to review), so K re-selects one first — changing your
  // mind is a keypress away. Keys typed inside the edit stay text.
  await page.keyboard.press('k');
  await page.keyboard.press('e');
  const area = cards.locator('textarea');
  await expect(area.first()).toBeVisible();
  await area.first().fill('');
  await page.keyboard.type('jark');
  await expect(area.first()).toHaveValue('jark');
  await expect(window.locator('.t3-count')).toContainText(`2 of ${total} decided`);
  await page.keyboard.press('Escape');
  await expect(area).toHaveCount(0);

  // ? opens the shortcuts popover; ? closes it again.
  await page.keyboard.press('?');
  await expect(window.locator('.t3-help')).toBeVisible();
  await page.keyboard.press('?');
  await expect(window.locator('.t3-help')).toBeHidden();

  // The decided states survive a restart: one accepted, one rejected, the rest
  // still pending. The reload restores the #/tailor hash, so step back to Home
  // first — opening Tailor for a job always goes through a view change, which
  // is how the app itself reaches it.
  await page.reload({ waitUntil: 'domcontentloaded' });
  await window.evaluate(() => window.App.go('home'));
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id, { back: { label: 'Find', go() {} } })), jobId);
  await expect(window.locator('.t3-count')).toContainText(`2 of ${total} decided`, { timeout: 15_000 });
  const states = await window.evaluate(() => [...document.querySelectorAll('.t3-note')].map(n => n.dataset.state));
  expect(states.filter(s => s === 'accepted')).toHaveLength(1);
  expect(states.filter(s => s === 'rejected')).toHaveLength(1);
});