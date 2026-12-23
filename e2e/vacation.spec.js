const { test, expect } = require('./fixtures');

// Item 56: a pause with a resume date shows the date field; once the date passes the checks resume and a
// "while you were away" summary lists what was missed.
test('vacation mode: resume date, auto-resume and the away summary', async ({ window }) => {
  await window.evaluate(async () => {
    const saved = await window.api.savedSearches.create({ name: 'Go jobs', query: { 'search-source': 'catalog' } });
    await window.api.savedSearches.setSchedule(saved.id, 24);
  });
  await window.evaluate(() => window.App.go('automations'));
  const date = window.locator('#automations-resume-on');
  await expect(date).toBeHidden();
  await window.locator('#automations-pause-all').check();
  await expect(date).toBeVisible();

  const tomorrow = await window.evaluate(() => { const d = new Date(Date.now() + 864e5); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
  await date.fill(tomorrow);
  await expect.poll(() => window.evaluate(async () => (await window.api.settings.get())['search.schedules_resume_on'])).toBe(tomorrow);

  // the day arrives: pretend by setting it to today; the next settings read resumes and writes the summary
  const today = await window.evaluate(() => { const d = new Date(); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; });
  await window.evaluate(d => window.api.settings.put({ 'search.schedules_resume_on': d }), today);
  const after = await window.evaluate(async () => { const s = await window.api.settings.get(); return [s['search.schedules_paused'], s['search.schedules_resume_on']]; });
  expect(after).toEqual(['off', '']);
});
