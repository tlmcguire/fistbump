const { test, expect } = require('./fixtures');

// Item 35: the Kit's short emails — thank-you, follow-up, withdrawal. The
// default Instant engine is deterministic, so grounding comes from the resume
// and follow-up timing only from the tracker's real date_applied.

const openKit = async (window, jobId) => {
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id, { back: { label: 'Find', go() {} } })), jobId);
  await window.locator('button:has-text("Cover letter & Q&A")').click();
};

// Cards re-sort newest-first, so find them by their kind badge instead of position.
const cardFor = (window, badge) =>
  window.locator('.draft-card').filter({ has: window.locator(`.engine-badge:text-is("${badge}")`) });

test('the Kit drafts short thank-you, follow-up and withdrawal emails', async ({ window, page }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', skills: ['sql', 'go'] });
  });
  const { jobId } = await window.evaluate(async () => {
    const api = window.api;
    const job = await api.jobs.create({ source: 'pasted', position_title: 'Backend Engineer', company_name: 'Acme',
      raw_text: 'Backend Engineer\n\nRequirements:\n- Go\n- SQL\n' });
    const applied = new Date(Date.now() - 21 * 86400000).toISOString().slice(0, 10);
    await api.applications.create({ job_id: job.id, status: 'Applied', date_applied: applied });
    return { jobId: job.id };
  });

  await openKit(window, jobId);

  // Thank-you: grounded in the job, capped, kind badge honest.
  await window.locator('.drafts-quickbar button:has-text("+ Thank-you")').click();
  const ty = cardFor(window, 'Thank-you');
  await expect(ty).toBeVisible({ timeout: 15_000 });
  const tyText = await ty.locator('textarea').inputValue();
  expect(tyText).toContain('Acme');
  expect(tyText).toContain('Backend Engineer');
  expect(tyText.trim().split(/\s+/).length).toBeLessThanOrEqual(150);
  await expect(ty.locator('.card-head span.hint')).toHaveText(/\d+\/150 words/);

  // Follow-up: timing language comes from the real date_applied, never invented.
  await window.locator('.drafts-quickbar button:has-text("+ Follow-up")').click();
  const fu = cardFor(window, 'Follow-up');
  await expect(fu).toBeVisible({ timeout: 15_000 });
  const fuText = await fu.locator('textarea').inputValue();
  expect(fuText).toMatch(/about \d+ (weeks|days) since I applied/);

  // Tone control: formal changes the salutation and sign-off on the next draft.
  await window.locator('[aria-label="Email tone for short-email drafts"] button:has-text("Formal")').click();
  await window.locator('.drafts-quickbar button:has-text("+ Thank-you")').click();
  await expect(ty.locator('textarea')).toHaveValue(/Sincerely,/);
  const formalText = await ty.locator('textarea').inputValue();
  expect(formalText).toContain('Hiring Team');

  // Withdrawal says so and stays short.
  await window.locator('.drafts-quickbar button:has-text("+ Withdrawal")').click();
  const wd = cardFor(window, 'Withdrawal');
  await expect(wd).toBeVisible({ timeout: 15_000 });
  const wdText = await wd.locator('textarea').inputValue();
  expect(wdText.toLowerCase()).toContain('withdraw');
  expect(wdText.trim().split(/\s+/).length).toBeLessThanOrEqual(150);

  // Copy puts the draft on the clipboard.
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await ty.locator('.tailor-actions button:has-text("Copy")').click();
  await expect(ty.locator('span.hint', { hasText: 'Copied.' })).toBeVisible();
  const clip = await page.evaluate(() => navigator.clipboard.readText());
  expect(clip).toContain('Backend Engineer');
});

test('a follow-up without a tracked application invents no timing', async ({ window }) => {
  const jobId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor' });
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Data Analyst', company_name: 'Zeta',
      raw_text: 'Data Analyst\n\nRequirements:\n- SQL\n' });
    return job.id;
  });

  await openKit(window, jobId);
  await window.locator('.drafts-quickbar button:has-text("+ Follow-up")').click();
  const fu = cardFor(window, 'Follow-up');
  await expect(fu).toBeVisible({ timeout: 15_000 });
  const fuText = await fu.locator('textarea').inputValue();
  expect(fuText).not.toMatch(/(weeks|days) since/);
});