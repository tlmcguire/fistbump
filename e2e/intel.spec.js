const { test, expect } = require('./fixtures');

// The Intel page: what was learned and why, the career record after a job is landed, and the backup.
// Pay and dates are set through the API; everything the person does is driven through the page.

async function seed(window) {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    await window.api.resume.createExperience({ job_title: 'Data Analyst', company_name: 'Cyberdyne', start_date: '2024-02-01', skills: ['sql'], description: '- Wrote SQL reports' });
    const jobs = [
      ['Northwind', 'Senior Data Analyst', 'Remote', 'Applied', 120000],
      ['Globex', 'Analytics Engineer', 'Remote', 'Interviewing', 150000],
      ['Initech', 'Business Analyst', 'On-site', null, 90000],
      ['Aperture', 'Senior Data Analyst', 'Remote', null, 135000],
      ['Black Mesa', 'Data Analyst', 'Remote', null, 128000],
      ['Tyrell', 'Analytics Engineer', 'Remote', null, 140000],
    ];
    for (const [company, title, mode, status, pay] of jobs) {
      const job = await window.api.jobs.create({ source: 'pasted', company_name: company, position_title: title, work_mode: mode,
        pay_min: pay, pay_max: pay, raw_text: `${title} at ${company}\nRequirements: SQL, Python\nWe are hiring a ${title}.` });
      if (status) await window.api.applications.create({ job_id: job.id, status });
    }
  });
}

test('the Intel page has its four tabs and shows what a week looked like', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => window.App.go('intelligence'));
  await expect(window.locator('#view-intelligence h1')).toContainText('intel');
  await expect(window.locator('#int3-tab-career')).toBeVisible();
  await expect(window.locator('#int3-digest')).toContainText('new jobs');
  await window.locator('.int3-explain').first().click();
  await expect(window.locator('.int3-why-text:not([hidden])').first()).toContainText('Rated');
});

test('a learned trait shows its evidence and can be ignored, then learned again', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => { window.location.hash = '#/intelligence/taste'; });
  const sql = window.locator('.int3-affinities li', { hasText: 'sql' }).first();
  await expect(sql.locator('.int3-evidence')).toContainText('Based on:');
  await sql.locator('.int3-ignore').click();
  await expect(window.locator('#int3-muted')).toContainText('sql');
  await expect(window.locator('.int3-affinities li', { hasText: 'Based on' }).filter({ has: window.locator('b', { hasText: /^sql$/ }) })).toHaveCount(0);
  await window.locator('#int3-muted').getByRole('button', { name: 'Learn again' }).click();
  await expect(window.locator('#int3-muted')).toHaveCount(0);
  await expect(window.locator('.int3-affinities li', { hasText: 'sql' }).first()).toBeVisible();
});

test('landing a job, logging a win and adding it to the resume', async ({ window }) => {
  await seed(window);
  await window.evaluate(() => { window.location.hash = '#/intelligence/career'; });
  await expect(window.locator('#int3-landed')).toBeVisible();
  await window.locator('#int3-career-company').fill('Cyberdyne');
  await window.locator('#int3-career-title').fill('Data Analyst');
  await window.locator('#int3-career-pay').fill('100000');
  await window.locator('#int3-landed').click();

  // landed: the market pays more, and says how many postings it rests on
  await expect(window.locator('#int3-career-save')).toBeVisible();
  const lever = window.locator('#int3-leverage');
  await expect(lever).toContainText('The market is paying more');
  await expect(lever).toContainText(/\d+ of \d+ comparable postings/);
  await expect(window.locator('#int3-win-nudge')).toBeVisible();

  await window.locator('#int3-win-title').fill('Rebuilt the weekly revenue report');
  await window.locator('#int3-win-impact').fill('cut prep time from 6 hours to 40 minutes');
  await window.locator('#int3-win-add').click();
  const win = window.locator('.int3-win').first();
  await expect(win).toContainText('- Rebuilt the weekly revenue report: cut prep time from 6 hours to 40 minutes');
  await win.locator('[data-act="use"]').click();
  await expect(win).toContainText('On your resume');
  const description = await window.evaluate(async () => (await window.api.resume.get()).experiences.find(e => e.company_name === 'Cyberdyne').description);
  expect(description).toBe('- Wrote SQL reports\n- Rebuilt the weekly revenue report: cut prep time from 6 hours to 40 minutes');

  // the packet carries the win and the market evidence
  await window.locator('#int3-packet-make').click();
  const packet = window.locator('#int3-packet');
  await expect(packet).toContainText('Review packet: Ada Okafor');
  await expect(packet).toContainText('Rebuilt the weekly revenue report');
  await expect(packet).toContainText('What the market pays');

  // landing paused the scheduled searches, and going back to the search keeps the record
  const paused = await window.evaluate(async () => (await window.api.settings.get())['search.schedules_paused']);
  expect(paused).toBe('on');
  await window.locator('#int3-back-to-search').click();
  await expect(window.locator('#int3-landed')).toBeVisible();
});

test('pay that is not clearly higher does not trigger the market nudge', async ({ window }) => {
  await seed(window);
  await window.evaluate(async () => {
    await window.api.intelligence.putCareer({ landed: true, company: 'Cyberdyne', title: 'Data Analyst', pay: 250000, watch: true });
    window.location.hash = '#/intelligence/career';
  });
  const lever = window.locator('#int3-leverage');
  await expect(lever).toBeVisible();
  await expect(lever).not.toContainText('The market is paying more');
});

test('a backup restores what Intel held, and a wrong passphrase changes nothing', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.intelligence.putSkill({ name: 'Rust', status: 'learning', since: '2026-02-01', at_work: true });
    await window.api.intelligence.putWin({ title: 'Shipped the importer', impact: '10x faster', occurred_on: '2026-05-10', tags: ['go'] });
    window.location.hash = '#/intelligence/taste';
  });
  await expect(window.locator('#int3-backup-pass')).toBeVisible();
  const data = await window.evaluate(async () => (await window.api.intelligence.exportBackup({ passphrase: 'correct horse battery' })).data);
  expect(Buffer.from(data, 'base64').toString('latin1')).not.toContain('Shipped');

  await window.evaluate(() => window.api.intelligence.forget());
  const refused = await window.evaluate(async d => {
    try { await window.FistBumpAPI.request(() => window.api.intelligence.importBackup({ passphrase: 'not the passphrase', data: d })); return 'ok'; } catch (e) { return e.message; }
  }, data);
  expect(refused).toMatch(/passphrase/i);
  expect(await window.evaluate(async () => (await window.api.intelligence.get()).wins.length)).toBe(0);

  await window.evaluate(d => window.api.intelligence.importBackup({ passphrase: 'correct horse battery', data: d }), data);
  const restored = await window.evaluate(async () => { const o = await window.api.intelligence.get(); return { wins: o.wins.map(w => w.title), skills: o.tracked.map(s => `${s.name}|${s.since}|${s.at_work}`) }; });
  expect(restored).toEqual({ wins: ['Shipped the importer'], skills: ['Rust|2026-02-01|true'] });
});

test('the on-device model is told what the person likes, and a toggle turns it off', async ({ window }) => {
  await window.evaluate(async () => {
    await window.api.intelligence.putPreference({ kind: 'skill', value: 'rust', polarity: 1, note: 'I want to stay hands-on' });
    window.location.hash = '#/intelligence/taste';
  });
  const toggle = window.locator('#int3-tailor');
  await expect(toggle).toBeChecked();
  await toggle.uncheck();
  await expect.poll(() => window.evaluate(async () => (await window.api.settings.get())['intelligence.tailor'])).toBe('off');
  await expect(window.locator('#int3-tailor')).not.toBeChecked();
});

test('a red skill gap is resolved from its chip on the overview', async ({ window }) => {
  await seed(window);
  // a second gap, to try the "I have this" path on
  await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'pasted', company_name: 'Initech Two', position_title: 'BI Analyst',
      raw_text: 'BI Analyst at Initech Two\nRequirements: Tableau, SQL\nWe are hiring a BI analyst.' });
  });
  await window.evaluate(() => window.App.go('intelligence'));

  // "I am working on this" turns the python gap amber
  const pythonRow = window.locator('.int3-bar-row.gap', { hasText: /python/i }).first();
  await expect(pythonRow).toContainText('Gap');
  await pythonRow.locator('button.int3-tag').click();
  await expect(pythonRow.locator('.int3-tag-menu')).toBeVisible();
  // the choices are menuitems inside the menu, per their ARIA roles
  await pythonRow.getByRole('menuitem', { name: 'I am working on this' }).click();
  await expect(window.locator('.int3-bar-row.learning', { hasText: /python/i }).first()).toContainText('Learning');

  // Undo puts it back to a gap
  const learningPython = window.locator('.int3-bar-row.learning', { hasText: /python/i }).first();
  await learningPython.locator('button.int3-tag').click();
  await learningPython.getByRole('menuitem', { name: 'Undo' }).click();
  await expect(window.locator('.int3-bar-row.gap', { hasText: /python/i }).first()).toContainText('Gap');

  // "I have this" turns the tableau gap green and puts it on the resume
  const tableauRow = window.locator('.int3-bar-row.gap', { hasText: /tableau/i }).first();
  await tableauRow.locator('button.int3-tag').click();
  await tableauRow.getByRole('menuitem', { name: 'I have this' }).click();
  await expect(window.locator('.int3-bar-row.have', { hasText: /tableau/i }).first()).toContainText('You have it');
  const skills = await window.evaluate(async () => (await window.api.resume.get()).profile.skills);
  expect(skills.map(s => s.toLowerCase())).toContain('tableau');

  // Undo takes it back off the resume
  const haveTableau = window.locator('.int3-bar-row.have', { hasText: /tableau/i }).first();
  await haveTableau.locator('button.int3-tag').click();
  await haveTableau.getByRole('menuitem', { name: 'Remove from resume' }).click();
  await expect(window.locator('.int3-bar-row.gap', { hasText: /tableau/i }).first()).toContainText('Gap');
  const skillsAfter = await window.evaluate(async () => (await window.api.resume.get()).profile.skills);
  expect(skillsAfter.map(s => s.toLowerCase())).not.toContain('tableau');
});
