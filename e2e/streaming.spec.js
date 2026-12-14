const { test, expect } = require('./fixtures');

// While a model writes, the Tailor shows the part it is on as a draft that fills in. A draft is a preview: no controls.
test('a streamed draft fills in while the round runs, with no way to act on it', async ({ window }) => {
  const jobId = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', summary: 'Analyst who likes SQL.', skills: ['sql'] });
    const job = await window.api.jobs.create({ source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater',
      raw_text: 'Data Analyst\nTidewater\n\nRequirements:\n- SQL\n- Python' });
    const rev = await window.api.revisions.create({ job_id: job.id });
    window.__rev = rev.id;
    return job.id;
  });
  // Hold the round in "running" so the wait screen stays up, however fast the rules engine finished.
  await window.evaluate(() => {
    const get = window.api.revisions.get, list = window.api.revisions.list;
    const running = r => ({ ...r, status: 'running' });
    window.api.revisions.get = async id => running(await get(id));
    window.api.revisions.list = async j => (await list(j)).map(running);
  });
  await window.evaluate(id => window.App.ensure('tailor').then(() => window.Tailor.open(id)), jobId);
  await expect(window.locator('.writing')).toBeVisible();
  await expect(window.locator('#draft-stream .draft-card')).toHaveCount(0);
  const skeletons = await window.locator('#tailor-skeletons .skeleton').count();

  const revId = await window.evaluate(() => window.__rev);
  const send = preview => window.evaluate(([rev, p]) => window.dispatchEvent(new CustomEvent('fistbump:events', {
    detail: { name: 'revision-progress', data: { revision_id: rev, stage: 'chunk', section: 'summary', label: 'Summary', preview: p } } })), [revId, preview]);
  await send('Analyst who');
  const card = window.locator('#draft-stream .draft-card');
  await expect(card).toHaveCount(1);
  await expect(card).toContainText('Analyst who');
  await expect(card).toContainText('Draft, still being written');
  await send('Analyst who writes SQL for the logistics team');
  await expect(card).toHaveCount(1); // the same part fills in; it does not stack
  await expect(card).toContainText('logistics team');
  await expect(window.locator('#tailor-skeletons .skeleton')).toHaveCount(skeletons - 1);
  await expect(card.locator('button')).toHaveCount(0); // nothing to accept until the checked result arrives

  // An event for some other round is ignored.
  await window.evaluate(() => window.dispatchEvent(new CustomEvent('fistbump:events', {
    detail: { name: 'revision-progress', data: { revision_id: 99999, stage: 'chunk', section: 'skills', label: 'Skills', preview: 'x' } } })));
  await expect(window.locator('#draft-stream .draft-card')).toHaveCount(1);
});
