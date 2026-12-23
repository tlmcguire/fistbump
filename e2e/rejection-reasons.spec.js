const { test, expect } = require('./fixtures');

// Item 95: why applications stop. A reason is offered (never forced) when an application moves to
// Rejected, can be set or changed later, is validated by the API, and feeds the Tracker analytics.

// Makes `count` manual jobs, each tracked, and returns the application ids. A fresh backend has no
// profile, and an application needs one.
const makeApps = async (window, count, company = 'Acme') => window.evaluate(async ([count, company]) => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const ids = [];
  for (let i = 0; i < count; i++) {
    const job = await window.api.jobs.create({ source: 'manual', position_title: `Analyst ${i}`, company_name: `${company} ${i}` });
    ids.push((await window.api.applications.create({ job_id: job.id })).id);
  }
  return ids;
}, [count, company]);

test('the API takes a reason only while Rejected and rejects unknown ids', async ({ window }) => {
  const [id] = await makeApps(window, 1);
  const result = await window.evaluate(async id => {
    const out = {};
    const attempt = async (key, patch) => { try { out[key] = await window.api.applications.update(id, patch); } catch (err) { out[key] = { error: err.message }; } };
    await attempt('early', { rejection_reason: 'compensation' });
    await attempt('rejected', { status: 'Rejected', rejection_reason: 'compensation', rejection_note: 'Band was low' });
    await attempt('bogus', { rejection_reason: 'bad_taste' });
    await attempt('away', { status: 'Applied' });
    out.events = await window.api.applications.events(id);
    return out;
  }, id);
  expect(result.early.error).toBeTruthy();
  expect(result.rejected.rejection_reason).toBe('compensation');
  expect(result.rejected.rejection_note).toBe('Band was low');
  expect(result.bogus.error).toBeTruthy();
  expect(result.away.rejection_reason).toBeNull();
  expect(result.away.rejection_note).toBeNull();
  expect(result.events.filter(e => e.kind === 'rejection_reason').map(e => e.detail)).toEqual(['compensation', '(cleared)']);
});

test('moving to Rejected offers a picker; saving shows the chip and the analytics', async ({ window }) => {
  const [id] = await makeApps(window, 1);
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector(`tr[data-id="${id}"]`);

  await window.locator(`tr[data-id="${id}"] select.tr3-stage-select`).selectOption('Rejected');
  const form = window.locator(`tr.tr3-why-row[data-for="${id}"] form`);
  await expect(form).toBeVisible();
  await expect(form.getByRole('group', { name: 'What happened?' })).toBeVisible();

  await form.getByLabel('Compensation').check();
  await form.locator('textarea').fill('Band was well under the posting');
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toHaveCount(0);

  const chip = window.locator(`tr[data-id="${id}"] .tr3-why-chip`);
  await expect(chip).toHaveText('Compensation');

  // The analytics block says plainly that one rejection is too few to read anything into.
  const block = window.getByTestId('why-block');
  await expect(block).toBeVisible();
  await expect(block.getByText('Why applications stop')).toBeVisible();
  await expect(window.getByTestId('why-small')).toContainText('Only 1 rejected so far');
  await expect(window.getByTestId('why-insight')).toHaveCount(0);
  await block.getByText('View as table').click();
  await expect(block.locator('table').first()).toContainText('Compensation');

  // Editable later from the chip, and the saved note is there.
  await chip.click();
  await expect(form.locator('textarea')).toHaveValue('Band was well under the posting');
  await form.getByRole('radio', { name: 'Timing or headcount' }).check();
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(chip).toHaveText('Timing or headcount');

  // Moving away clears the reason and hides the chip.
  await window.locator(`tr[data-id="${id}"] select.tr3-stage-select`).selectOption('Applied');
  await expect(window.locator(`tr[data-id="${id}"] .tr3-why-chip`)).toHaveCount(0);
  const app = await window.evaluate(async id => (await window.api.applications.list({ archived: 'include' })).find(a => a.id === id), id);
  expect(app.rejection_reason).toBeNull();
});

test('the offer can be dismissed, is remembered, and is never forced', async ({ window }) => {
  const [id] = await makeApps(window, 1);
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector(`tr[data-id="${id}"]`);
  const select = window.locator(`tr[data-id="${id}"] select.tr3-stage-select`);
  const form = window.locator(`tr.tr3-why-row[data-for="${id}"] form`);

  await select.selectOption('Rejected');
  await expect(form).toBeVisible();
  await form.getByRole('button', { name: 'Not now' }).click();
  await expect(form).toHaveCount(0);
  // Nothing was saved, the application is still Rejected, and it reads as an unknown reason.
  expect((await window.evaluate(async id => (await window.api.applications.list({ archived: 'include' })).find(a => a.id === id), id)).status).toBe('Rejected');
  await expect(window.locator(`tr[data-id="${id}"] .tr3-why-chip`)).toHaveText('Add a reason');
  await expect(window.getByTestId('why-block')).toContainText('1 rejection has no reason');

  // The dismissal is remembered across a re-draw of the view.
  await window.evaluate(() => { window.App.go('home'); });
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector(`tr[data-id="${id}"]`);
  await expect(form).toHaveCount(0);

  // Escape closes the picker too, and the chip reopens it.
  await window.locator(`tr[data-id="${id}"] .tr3-why-chip`).click();
  await expect(form).toBeVisible();
  await expect(form.getByRole('radio').first()).toBeFocused();
  await window.keyboard.press('Escape');
  await expect(form).toHaveCount(0);
});

test('with ten rejections and one clear leader the block names it', async ({ window }) => {
  const ids = await makeApps(window, 10);
  await window.evaluate(async ids => {
    const reasons = ['compensation', 'compensation', 'compensation', 'compensation', 'compensation', 'compensation', 'no_response', 'no_response', 'position_filled', null];
    for (let i = 0; i < ids.length; i++) {
      await window.api.applications.update(ids[i], { status: 'Applied' });
      await window.api.applications.update(ids[i], { status: 'Rejected', rejection_reason: reasons[i] });
    }
  }, ids);
  const stats = await window.evaluate(() => window.api.applications.stats());
  expect(stats.by_rejection_reason.total).toBe(10);
  expect(stats.by_rejection_reason.reasons[0]).toMatchObject({ reason: 'compensation', count: 6, share: 0.6 });
  expect(stats.by_rejection_reason.reasons.find(r => r.reason === 'unknown').count).toBe(1);

  await window.evaluate(() => { window.App.go('tracker'); });
  const insight = window.getByTestId('why-insight');
  await expect(insight).toContainText('Compensation is the most common reason: 6 of 10 rejections (60%).');
  await expect(window.getByTestId('why-small')).toHaveCount(0);
});
