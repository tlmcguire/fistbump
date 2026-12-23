const { test, expect } = require('./fixtures');

// Item 80: the tailor loop for a screen reader. Roles, names, live-region text and focus are asserted directly
// (no axe dependency): the whole review is done with the keyboard, and after each step the announcement, the
// accessible names and where focus sits are checked. A real screen reader is still a manual check.
async function seedResume(window) {
  await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    await api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01',
      skills: ['sql', 'kubernetes'], description: '- Ran Kubernetes clusters for the survey team\n- Wrote SQL reports for the finance team' });
  });
}
const polite = window => window.locator('[data-announcer="polite"]');
const focusInfo = window => window.evaluate(() => {
  const a = document.activeElement;
  return { tag: a?.tagName, cls: a?.className || '', label: a?.getAttribute('aria-label') || '', note: !!a?.closest('.t3-note'), isNote: a?.classList.contains('t3-note') };
});

test('the review loop is operable and announced with the keyboard alone', async ({ window, page }) => {
  await seedResume(window);
  const { jobId, revId } = await window.evaluate(async () => {
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Data Engineer', company_name: 'Acme',
      raw_text: 'Data Engineer\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n' });
    const rev = await window.api.revisions.create({ job_id: job.id, engine: 'rules' });
    return { jobId: job.id, revId: rev.id };
  });
  await expect.poll(async () => (await window.evaluate(id => window.api.revisions.get(id), revId)).status, { timeout: 20_000 }).toBe('done');
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id, { back: { label: 'Find', go() {} } })), jobId);

  const cards = window.locator('.t3-note');
  await expect(cards.first()).toBeVisible({ timeout: 15_000 });
  const total = await cards.count();
  expect(total).toBeGreaterThanOrEqual(2);

  // Names and roles: every card is a named group (not a landmark) that carries its state; every control has a
  // name that includes the visible word, with the shortcut declared and the <kbd> hidden from the name.
  for (let i = 0; i < total; i++) {
    await expect(cards.nth(i)).toHaveAttribute('role', 'group');
    await expect(cards.nth(i)).toHaveAttribute('aria-label', /: suggested change, To review$/);
    await expect(cards.nth(i).getByRole('button', { name: `Accept change ${i + 1}` })).toHaveAttribute('aria-keyshortcuts', 'A');
    await expect(cards.nth(i).getByRole('button', { name: `Reject change ${i + 1}` })).toHaveAttribute('aria-keyshortcuts', 'R');
    await expect(cards.nth(i).getByRole('button', { name: `Edit change ${i + 1}` })).toHaveAttribute('aria-keyshortcuts', 'E');
  }
  // Added words are not marked by colour alone: underlined, and "(added)" is there for a screen reader.
  const ins = window.locator('.t3-text ins').first();
  if (await ins.count()) {
    expect(await ins.evaluate(n => getComputedStyle(n).textDecorationLine)).toContain('underline');
    await expect(window.locator('.t3-text ins + .visually-hidden').first()).toHaveText(/\(added\)/);
  }
  // Nothing in the review is a noisy live region: the fit meter and the wait screen do not announce on their own.
  await expect(window.locator('.t3-meter[aria-live], .t3-meter[role="status"]')).toHaveCount(0);

  // The shortcuts button is a real control with its state.
  const helpBtn = window.getByRole('button', { name: 'Keyboard shortcuts' });
  await expect(helpBtn).toHaveAttribute('aria-expanded', 'false');

  // J moves focus onto the card itself (real DOM focus, aria-current).
  await page.keyboard.press('j');
  await expect(cards.nth(1)).toBeFocused();
  await expect(cards.nth(1)).toHaveAttribute('aria-current', 'true');
  await page.keyboard.press('k');
  await expect(cards.nth(0)).toBeFocused();

  // A accepts: announced with the running count, the card's name now says Accepted, focus lands on the next card.
  await page.keyboard.press('a');
  await expect(polite(window)).toHaveText(new RegExp(`^Accepted\\. 1 of ${total} decided`));
  await expect(cards.nth(0)).toHaveAttribute('aria-label', /, Accepted$/);
  await expect(cards.nth(1)).toBeFocused();

  // The rest by R (the last one finishes the review).
  for (let i = 1; i < total; i++) {
    await page.keyboard.press('r');
    await expect(polite(window)).toHaveText(new RegExp(`^Rejected\\. ${i + 1} of ${total} decided`));
    await expect(cards.nth(i)).toHaveAttribute('aria-label', /, Rejected$/);
  }
  // Deciding the last one says so and puts focus on the Build button, not on the page.
  await expect(polite(window)).toHaveText(/All decided\. Build the tailored resume when you are ready\./);
  const build = window.getByRole('button', { name: 'Build tailored resume' });
  await expect(build).toBeEnabled();
  await expect(build).toBeFocused();

  // Changing your mind: K re-selects a card, E opens the edit with focus in the field; Esc lands back on the card.
  await page.keyboard.press('k');
  await expect(cards.nth(0)).toBeFocused();
  await page.keyboard.press('e');
  const area = cards.nth(0).locator('textarea');
  await expect(area).toBeFocused();
  await expect(area).toHaveAccessibleName(/^Edit /);
  await page.keyboard.press('Escape');
  await expect(cards.nth(0)).toBeFocused();
  await expect(polite(window)).toHaveText('Edit canceled');
  // ...and Ctrl+Enter saves, announced, focus on the card again.
  await page.keyboard.press('e');
  await expect(area).toBeFocused();
  await page.keyboard.press('Control+Enter');
  await expect(polite(window)).toHaveText(new RegExp(`^Edit saved\\. ${total} of ${total} decided`));
  await expect(cards.nth(0)).toBeFocused();
  await expect(cards.nth(0)).toHaveAttribute('aria-label', /, Edited by you$/);

  // ? moves focus into the shortcuts dialog (named); ? again, or Esc, closes it and gives focus back.
  await page.keyboard.press('?');
  const help = window.getByRole('dialog', { name: 'Review keyboard shortcuts' });
  await expect(help).toBeFocused();
  await expect(helpBtn).toHaveAttribute('aria-expanded', 'true');
  await page.keyboard.press('Escape');
  await expect(help).toBeHidden();
  await expect(cards.nth(0)).toBeFocused();
  await expect(helpBtn).toHaveAttribute('aria-expanded', 'false');

  // The whole thing never needed a pointer, and Tab alone reaches the buttons (screen-reader browse mode swallows
  // single letters, so the buttons are the way in for them).
  await cards.nth(0).focus();
  await page.keyboard.press('Tab');
  expect((await focusInfo(window)).tag).toBe('BUTTON');

  // Text contrast in this theme: at least 4.5:1 for the review's own text.
  const ratios = await window.evaluate(() => {
    const px = css => { const c = document.createElement('canvas'); c.width = c.height = 1; const g = c.getContext('2d'); g.clearRect(0, 0, 1, 1); g.fillStyle = css; g.fillRect(0, 0, 1, 1); return [...g.getImageData(0, 0, 1, 1).data]; };
    const lum = ([r, g, b]) => { const f = v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
    const bgOf = n => { for (let e = n; e; e = e.parentElement) { const c = px(getComputedStyle(e).backgroundColor); if (c[3] === 255) return c; } return [255, 255, 255, 255]; };
    const out = {};
    for (const sel of ['.t3-note-k', '.t3-count', '.t3-note .btn', '.t3-keys-btn', '.t3-hint']) {
      const n = document.querySelector(sel);
      if (!n) continue;
      const a = lum(px(getComputedStyle(n).color)), b = lum(bgOf(n));
      out[sel] = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    }
    return out;
  });
  for (const [sel, ratio] of Object.entries(ratios)) expect(ratio, sel).toBeGreaterThanOrEqual(4.5);
});

test('a streamed draft is read out in sentences, not tokens, and the wait screen is not a live region', async ({ window, page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  const jobId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', summary: 'Analyst who likes SQL.', skills: ['sql'] });
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater',
      raw_text: 'Data Analyst\nTidewater\n\nRequirements:\n- SQL\n- Python' });
    const rev = await window.api.revisions.create({ job_id: job.id });
    window.__rev = rev.id;
    return job.id;
  });
  await window.evaluate(() => {
    const get = window.api.revisions.get, list = window.api.revisions.list;
    const running = r => ({ ...r, status: 'running' });
    window.api.revisions.get = async id => running(await get(id));
    window.api.revisions.list = async j => (await list(j)).map(running);
  });
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id)), jobId);
  await expect(window.locator('.writing')).toBeVisible();

  // The wait screen announces once, in words, and its elapsed seconds are not live.
  await expect(polite(window)).toHaveText(/^Writing suggestions with the /);
  await expect(window.locator('.writing[role="status"], .writing [aria-live]:not(#draft-stream)')).toHaveCount(0);
  await expect(window.locator('#draft-stream')).toHaveAttribute('aria-live', 'off');

  const revId = await window.evaluate(() => window.__rev);
  const send = preview => window.evaluate(([rev, p]) => window.dispatchEvent(new CustomEvent('fistbump:events', {
    detail: { name: 'revision-progress', data: { revision_id: rev, stage: 'chunk', section: 'summary', label: 'Summary', preview: p } } })), [revId, preview]);

  // Tokens that do not finish a sentence say nothing.
  await send('Analyst'); await send('Analyst who'); await send('Analyst who writes');
  await window.waitForTimeout(150);
  await expect(polite(window)).not.toHaveText(/Analyst/);
  // The first finished sentence is read once, with the part named.
  await send('Analyst who writes SQL for the logistics team. Ships');
  await expect(polite(window)).toHaveText('Summary: Analyst who writes SQL for the logistics team.');
  // The draft card itself is not the live region, and the reduced-motion preference stops its entrance animation.
  expect(await window.locator('.draft-card').evaluate(n => getComputedStyle(n).animationName)).toBe('none');
});
