const { test, expect } = require('./fixtures');


test('Home draws the journey, Pico names the next step, and a finished step gets one moment', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
    await window.api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01', skills: ['sql'], description: '- Wrote SQL', impact: 'Cut report time 40%' });
    await window.api.resume.createEducation({ institution: 'Coastal University', degree_level: 'B.S.', discipline: 'CS', graduation_date: '2024-05-01' });
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  const thread = window.getByRole('list', { name: 'Your progress' });
  await expect(thread.locator('li')).toHaveCount(5);
  await expect(thread.locator('li.done')).toHaveCount(1);
  await expect(thread.locator('li.now')).toContainText('Job saved');
  await expect(window.locator('.home3-scene')).toContainText('save it');
  await window.screenshot({ path: '/private/tmp/claude-501/s/333666081316/scratchpad/journey-1.png' });
  // the first visit only records where you are; saving a job is the moment
  await expect(window.locator('.milestone')).toHaveCount(0);
  await window.evaluate(() => window.api.jobs.create({ source: 'pasted', position_title: 'Analyst', company_name: 'Acme', raw_text: 'Role\n\nRequirements:\n- SQL' }));
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await expect(window.locator('.milestone')).toContainText('A job to aim at');
  await expect(window.getByRole('list', { name: 'Your progress' }).locator('li.now')).toContainText('Tailored');
  await window.screenshot({ path: '/private/tmp/claude-501/s/333666081316/scratchpad/journey-2.png' });
});
