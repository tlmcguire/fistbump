const { test, expect } = require('./fixtures');

// Search that answers from what it kept, one listing layout, a fit that explains itself, and Save that turns into Tailor.

const posting = (n, extra = {}) => ({
  source: 'greenhouse', board: 'acme', external_id: String(1000 + n), id: undefined,
  position_title: `Data Engineer ${n}`, company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  pay_min: 120000, pay_max: 150000, updated_at: new Date().toISOString(),
  raw_text: `Data Engineer ${n}\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${1000 + n}`, ...extra,
});
const result = postings => ({ postings, matched: postings.length, boards_searched: 1, boards_total: 1, postings_scanned: postings.length, errors: [] });

async function seedResume(window) {
  await window.evaluate(async () => {
    const api = window.api;
    await api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    await api.resume.createExperience({ job_title: 'Research Assistant', company_name: 'Coastal University', start_date: '2022-01-01',
      skills: ['sql'], description: '- Wrote SQL reports for the finance team\n- Ran weekly surveys' });
  });
}

test('the Job page opens with a glance, explains its score, and a correction moves the score everywhere', async ({ window }) => {
  await seedResume(window);
  const id = await window.evaluate(async () => (await window.api.jobs.create({
    source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater Logistics', location: 'Boston, MA', work_mode: 'Hybrid',
    pay_min: 90000, pay_max: 110000,
    raw_text: 'Data Analyst\nTidewater Logistics\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes',
  })).id);
  await window.evaluate(jobId => window.JobPage.open(jobId), id);

  const hero = window.locator('.job3-hero');
  await expect(hero.locator('.job3-facts')).toContainText('Boston');
  await expect(hero.locator('.job3-facts')).toContainText('$90k');
  await expect(hero.locator('.glance-reqs')).toBeVisible();
  await expect(hero.locator('.glance-chips')).toContainText(/kubernetes/i);

  const panel = window.locator('.job3-fitpanel');
  await expect(panel.locator('.fit-score-n')).toHaveText('50%');
  await expect(panel.locator('.fit-point-have')).toContainText(/sql/i);
  await expect(panel.locator('.fit-bullet-text').first()).toContainText('Wrote SQL reports');
  await expect(panel.locator('.fit-point-gap')).toContainText(/kubernetes/i);
  await expect(window.locator('.job3-fit-n')).toHaveText('50%');

  await panel.locator('.fit-row.fit-gap').first().getByRole('button', { name: /I have this/ }).click();
  await expect(panel.locator('.fit-score-n')).toHaveText('100%');
  await expect(window.locator('.job3-fit-n')).toHaveText('100%'); //the score beside the next step follows
  await expect(panel.locator('.fit-corrections')).toContainText('1 correction');

  //kept: the same job opened again still carries the correction
  await window.evaluate(jobId => { window.App.go('home'); window.JobPage.open(jobId); }, id);
  await expect(window.locator('.job3-fitpanel .fit-score-n')).toHaveText('100%');
  await window.locator('.job3-fitpanel .fit-corrections').getByRole('button', { name: 'Reset' }).click();
  await expect(window.locator('.job3-fitpanel .fit-score-n')).toHaveText('50%');
});

test('"Open in resume" goes to the resume', async ({ window }) => {
  await seedResume(window);
  const id = await window.evaluate(async () => (await window.api.jobs.create({
    source: 'pasted', position_title: 'Analyst', company_name: 'Tidewater', raw_text: 'Analyst\n\nRequirements:\n- Experience with SQL' })).id);
  await window.evaluate(jobId => window.JobPage.open(jobId), id);
  await window.locator('.job3-fitpanel .fit-open').first().click();
  await expect(window.locator('#nav-resume')).toHaveAttribute('aria-current', 'page');
});

// The search backend is the real one, but the boards are the internet, so the answers are staged.
async function stageSearch(window, rows) {
  await window.evaluate(initial => {
    window.__answers = [initial];
    window.__calls = 0;
    window.__held = null;
    window.api.connectors.search = () => {
      window.__calls++;
      const next = window.__answers.shift();
      if (typeof next === 'function') return new Promise(resolve => { window.__held = value => resolve(value); });
      return Promise.resolve(next);
    };
  }, rows);
}
//where an element sits inside its scrolling pane: unaffected by the whole page being scrolled to reach a button
const within = (window, selector, paneSelector) => window.evaluate(([sel, pane]) =>
  document.querySelector(sel).getBoundingClientRect().top - document.querySelector(pane).getBoundingClientRect().top, [selector, paneSelector]);
const search = async (window, text, fields = {}) => {
  await window.evaluate(() => window.App.openTab('tab-find'));
  //The Find view loads on demand; wait until it is mounted so its form handlers are bound.
  await window.evaluate(() => window.App.ensure('jobs'));
  //the form is restored from storage when the view first mounts, so fields are set after it is open
  await window.evaluate(values => { for (const [id, value] of Object.entries(values)) document.getElementById(id).value = value; }, fields);
  await window.locator('#search-keywords').fill(text);
  await window.locator('#search-keywords').press('Enter');
};

test('a search asked before answers from what it kept, and new rows wait for the reader', async ({ window }) => {
  //a full page, so the list is taller than any window and its place can be kept by scrolling
  const rows = Array.from({ length: 20 }, (_, i) => posting(i + 1));
  await stageSearch(window, result(rows));
  await search(window, 'data engineer');
  await expect(window.locator('#result-list .result')).toHaveCount(20);

  //the same search again: the answer is on screen at once, the boards are asked behind it
  await window.evaluate(() => { window.__answers.push(() => {}); });
  await window.locator('#search-keywords').press('Enter');
  await expect(window.locator('#result-list .result')).toHaveCount(20);
  await expect(window.locator('#result-fresh')).toContainText('Showing results from');
  await expect(window.locator('#state-loading')).toBeHidden();

  //the reader opens a listing; then the boards answer with one more posting at the front
  await window.locator('#result-list .result').nth(3).locator('.result-open').click();
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 4');
  await window.evaluate(extra => window.__held(extra), result([posting(99), ...rows]));
  await expect(window.locator('#result-fresh')).toContainText('1 new match');
  await expect(window.locator('#result-list .result')).toHaveCount(20); //nothing moved
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 4');

  //the banner sits at the top of the list, so the reader is there to press Show: measure from that scroll position
  const show = window.locator('#result-fresh').getByRole('button', { name: 'Show' });
  await show.scrollIntoViewIfNeeded();
  const before = await within(window, '#result-list .result.selected', '#results-pane');
  //a pointer click would first scroll the pane to reach the button, which moves what is being measured
  await show.evaluate(button => button.click());
  await expect(window.locator('#result-list .result')).toHaveCount(21);
  await expect(window.locator('#result-list .result.selected .result-open')).toContainText('Data Engineer 4');
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 4');
  const after = await within(window, '#result-list .result.selected', '#results-pane');
  expect(Math.abs(after - before)).toBeLessThan(4); //the open listing stayed where it was in the list
});

test('an unread list is simply brought up to date, with no button', async ({ window }) => {
  const rows = Array.from({ length: 5 }, (_, i) => posting(i + 1));
  await stageSearch(window, result(rows));
  await search(window, 'engineer');
  await expect(window.locator('#result-list .result')).toHaveCount(5);
  await window.evaluate(() => { window.__answers.push(() => {}); });
  await window.locator('#search-keywords').press('Enter');
  await expect(window.locator('#result-fresh')).toContainText('Showing results from');
  await window.evaluate(extra => window.__held(extra), result([posting(50), ...rows]));
  await expect(window.locator('#result-list .result')).toHaveCount(6);
  await expect(window.locator('#result-fresh').getByRole('button')).toHaveCount(0);
});

test('with few matches the one filter that would help most is offered', async ({ window }) => {
  await stageSearch(window, result([posting(1)]));
  await window.evaluate(() => {
    window.api.connectors.suggest = async q => ({ matched: q.pay_min === 0 ? 41 : 1, postings: [] });
  });
  await search(window, 'data engineer', { 'search-pay-min': '150000' });
  const box = window.locator('#result-suggest');
  await expect(box).toBeVisible();
  await expect(box).toContainText('Only 1 match');
  await expect(box).toContainText('about 41');
  await expect(box.getByRole('button')).toContainText('Pay at least');
});

test('Save turns into Tailor on the same button, Pico speaks once, and Back returns to the same listing', async ({ window }) => {
  await seedResume(window);
  const rows = Array.from({ length: 4 }, (_, i) => posting(i + 1));
  await stageSearch(window, result(rows));
  await window.evaluate(() => {
    window.api.connectors.import = async postings => {
      const p = postings[0];
      const job = await window.api.jobs.create({ source: 'pasted',
        position_title: 'Data Engineer 2', company_name: 'Acme', raw_text: 'Data Engineer 2\n\nRequirements:\n- Experience with SQL' });
      return { imported: [{ ...job, board: p.board, external_id: p.external_id }], refreshed: [] };
    };
  });
  await search(window, 'data engineer');
  await window.locator('#result-list .result').nth(1).locator('.result-open').click();
  const button = window.locator('#save-listing');
  await expect(button).toHaveText('Save job');
  await expect(window.locator('#job-glance .glance-facts')).toContainText('Boston');
  await expect(window.locator('#job-glance .glance-facts')).toContainText('$120k');
  await expect(window.locator('#job-glance .glance-chips')).toContainText(/kubernetes/i);
  const before = await button.boundingBox();
  const beforeIn = await within(window, '#save-listing', '#detail-pane');

  await button.evaluate(node => node.click()); //not a pointer click, which would scroll the page to reach the button first
  await expect(window.locator('.answer-note')).toContainText('Saved');
  await expect(button).toHaveText('Tailor resume');
  await expect(button).not.toHaveClass(/\bpop\b/); //the small settle has finished
  const after = await button.boundingBox();
  const afterIn = await within(window, '#save-listing', '#detail-pane');
  expect(Math.abs(after.x - before.x)).toBeLessThan(2);
  expect(Math.abs(afterIn - beforeIn)).toBeLessThan(2); //inside its pane the button stays where it was
  await expect(window.locator('.milestone')).toContainText('first saved job');
  await window.locator('.milestone-x').click();
  await expect(window.locator('.milestone')).toHaveCount(0);

  await button.click();
  await expect(window.locator('#view-tailor')).toBeVisible();
  await expect(window.locator('.tailor-back')).toContainText('Back to Data Engineer 2');
  await expect(window.locator('#view-tailor select#tailor-job-select')).toHaveValue(/\d+/);

  await window.locator('.tailor-back').click();
  await expect(window.locator('#main')).toBeVisible();
  await expect(window.locator('#result-list .result.selected')).toHaveCount(1);
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 2');
  await expect(window.locator('#save-listing')).toHaveText('Tailor resume');
});

test('Move to Trash happens at once and the Undo notice brings the job back', async ({ window }) => {
  const id = await window.evaluate(async () => (await window.api.jobs.create({
    source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater', raw_text: 'Data Analyst\n\nRequirements:\n- SQL' })).id);
  await window.evaluate(jobId => window.JobPage.open(jobId), id);
  await window.locator('.job3-more summary').click();
  await window.locator('.job3-danger', { hasText: 'Move to Trash' }).click();

  const toast = window.locator('.undo-toast');
  await expect(toast).toContainText('Moved “Data Analyst” to the Trash'); //no confirm dialog came first
  expect((await window.evaluate(jobId => window.api.jobs.get(jobId), id)).trashed_at).toBeTruthy();

  await toast.getByRole('button', { name: 'Undo' }).click();
  await expect(toast).toHaveCount(0);
  expect((await window.evaluate(jobId => window.api.jobs.get(jobId), id)).trashed_at).toBeFalsy();
});

test('Tailor names the biggest gap for the chosen job before anything is generated', async ({ window }) => {
  await seedResume(window);
  const id = await window.evaluate(async () => (await window.api.jobs.create({
    source: 'pasted', position_title: 'Data Analyst', company_name: 'Tidewater',
    raw_text: 'Data Analyst\n\nRequirements:\n- Experience with SQL\n- Experience with Kubernetes' })).id);
  await window.evaluate(jobId => window.App.ensure('tailor').then(() => window.Tailor.open(jobId)), id);
  const line = window.locator('#view-tailor .stage-gap');
  await expect(line).toContainText('1 of 2 required skills are on your resume');
  await expect(line).toContainText('Biggest gap: Kubernetes');
});

test('the last search is read again quietly after the app opens, so its answer is fresh', async ({ window }) => {
  const query = { keywords: ['data engineer'], location: '', work_mode: 'Any', company: '', categories: [], posted_within: 0, exclude: [],
    pay_min: 0, pay_max: 0, require_pay: false, use_resume: false, min_fit: 0, max_missing: null, use_ratings: false,
    min_pay_rating: '', min_benefits: '', min_living: '', sort: 'relevance', limit: 25, source: '', include_community: false };
  //an answer kept an hour ago: old enough to refresh, young enough that the boards are still on disk
  const hourAgo = Date.now() - 3600000;
  await window.evaluate(([q, at, data]) => {
    localStorage.setItem('fistbump.last-query', JSON.stringify(q));
    localStorage.setItem('fistbump.search-cache', JSON.stringify([{ key: window.SearchState.queryKey(q), at, data }]));
  }, [query, hourAgo, result([posting(9)])]);
  await window.reload();
  //the boards are not asked for real: the app's search is stubbed in the moments before the prewarm runs
  await window.evaluate(posts => {
    window.__searches = [];
    window.api.connectors.search = async q => { window.__searches.push(q); return posts; };
  }, result([posting(1)]));
  await expect.poll(() => window.evaluate(([q, at]) => (window.SearchState.get(q)?.at || 0) > at, [query, hourAgo]), { timeout: 15000 }).toBe(true);
  expect(await window.evaluate(() => window.__searches.length)).toBe(1);
  expect(await window.evaluate(() => 'include_community' in window.__searches[0])).toBe(false);
  await expect(window.locator('#state-results')).toBeHidden(); //nothing was drawn
});

test('results: grouped by company, viewed rows tagged, J and K move through them, and the list says when it was checked', async ({ window }) => {
  const rows = [posting(1), posting(2, { company_name: 'Globex', board: 'globex' }), posting(3)];
  await window.evaluate(data => { window.api.connectors.search = async () => data; }, result(rows));
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.locator('#search-keywords').fill('Data Engineer');
  await window.locator('#search-form button[type="submit"]').click();
  await expect(window.locator('#result-list .result')).toHaveCount(3);
  await expect(window.locator('#result-checked-text')).toContainText('Checked just now');

  await window.locator('#group-by-company').check();
  await expect(window.locator('#result-list .result-group')).toHaveCount(1); //only Acme has two openings
  await expect(window.locator('#result-list .result-group')).toContainText('Acme');
  await expect(window.locator('#result-list .result-group')).toContainText('2 openings');
  await window.locator('#group-by-company').uncheck();
  await expect(window.locator('#result-list .result-group')).toHaveCount(0);

  await window.locator('#result-list .result-open').first().click();
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 1');
  await expect(window.locator('#result-list .result').first().locator('.result-viewed')).toHaveText('Viewed');
  await window.locator('#result-list .result-open').first().focus();
  await window.keyboard.press('j');
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 2');
  await window.keyboard.press('k');
  await expect(window.locator('#job-title')).toHaveText('Data Engineer 1');
});

test('archiving jobs in bulk offers Undo', async ({ window }) => {
  await window.evaluate(async () => {
    for (const t of ['One', 'Two']) await window.api.jobs.create({ source: 'pasted', position_title: `Job ${t}`, company_name: 'Tidewater', raw_text: `Job ${t}\n\nRequirements:\n- SQL` });
  });
  await window.locator('#nav-jobs').click();
  await expect(window.locator('.jl3-row')).toHaveCount(2);
  await window.locator('.jl3-row .jl3-check').nth(0).check();
  await window.locator('.jl3-row .jl3-check').nth(1).check();
  await window.locator('.jl3-bulk').getByRole('button', { name: 'Archive' }).click();
  await expect(window.locator('.jl3-row')).toHaveCount(0);
  const toast = window.locator('.undo-toast');
  await expect(toast).toContainText('Archived 2 jobs');
  await toast.getByRole('button', { name: 'Undo' }).click();
  await expect(window.locator('.jl3-row')).toHaveCount(2);
});

test('while the boards are read, the loading state counts boards and matches from the backend', async ({ window }) => {
  await window.evaluate(async () => {
    window.api.connectors.progress = async () => ({ active: true, boards_done: 40, boards_total: 120, matches: 7 });
    window.api.connectors.search = () => new Promise(() => {}); //never answers, so the loading state stays up
  });
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.locator('#search-keywords').fill('Software Engineer');
  await window.locator('#search-form button[type="submit"]').click();
  await expect(window.locator('#loading-count')).toHaveText('Read 40 of 120 boards · 7 matches so far');
  await expect(window.locator('#loading-progress')).toHaveJSProperty('value', 40);
});

test('the library lists tailored resumes, searches them and previews the PDF', async ({ window }) => {
  await seedResume(window);
  const ids = await window.evaluate(async () => {
    const out = [];
    for (const [title, company] of [['Data Analyst', 'Tidewater'], ['Platform Engineer', 'Globex']]) {
      const job = await window.api.jobs.create({ source: 'pasted', position_title: title, company_name: company, raw_text: `${title}\n\nRequirements:\n- SQL` });
      await window.api.tailored.createBlank(job.id, null);
      out.push(job.id);
    }
    return out;
  });
  await window.evaluate(() => { location.hash = '#/library'; });
  await expect(window.locator('.lib3-row')).toHaveCount(2);
  await expect(window.locator('.lib3-preview h2')).toBeVisible();
  await expect(window.locator('.lib3-preview .pdf-preview')).toBeVisible();

  //no row reaches under the preview
  const gap = await window.evaluate(() => {
    const edge = document.querySelector('.lib3-preview').getBoundingClientRect().left;
    return Math.max(...[...document.querySelectorAll('.lib3-row, .lib3-row *')].map(n => n.getBoundingClientRect().right)) - edge;
  });
  expect(gap).toBeLessThanOrEqual(0);

  await window.locator('#library-search').fill('globex');
  await expect(window.locator('.lib3-row')).toHaveCount(1);
  await expect(window.locator('.lib3-row')).toContainText('Platform Engineer');
  await expect(window.locator('.lib3-count')).toContainText('matching');
  await window.locator('#library-search').fill('Ada'); //words inside the resume itself
  await expect(window.locator('.lib3-row')).toHaveCount(2);
  await window.locator('#library-search').fill('zzzz');
  await expect(window.locator('.lib3-none')).toContainText('Try fewer words');
  expect(ids.length).toBe(2);

  //leaving: Esc, or the back button
  await window.locator('#library-search').fill('');
  await window.locator('.lib3-open').first().focus();
  await window.keyboard.press('Escape');
  await expect(window.locator('#view-list')).toBeVisible();
  await window.evaluate(() => { location.hash = '#/library'; });
  await window.locator('.lib3-back').click();
  await expect(window.locator('#view-list')).toBeVisible();
});

test('job sources: the keyed feeds ask for a key, and a saved key is never sent back', async ({ window }) => {
  const before = await window.evaluate(() => window.api.sources.status());
  const ids = before.sources.map(s => s.id);
  expect(ids).toEqual(expect.arrayContaining(['remotive', 'arbeitnow', 'himalayas', 'usajobs', 'adzuna', 'smartrecruiters', 'recruitee', 'workable', 'personio', 'bamboohr']));
  expect(before.sources.find(s => s.id === 'usajobs')).toMatchObject({ needs_key: true, has_key: false });
  expect(before.sources.find(s => s.id === 'remotive')).toMatchObject({ needs_key: false, has_key: true });

  await window.evaluate(() => window.api.sources.setKeys({ usajobs_key: 'secret-value-123', usajobs_email: 'me@example.com' }));
  const after = await window.evaluate(() => window.api.sources.status());
  expect(after.sources.find(s => s.id === 'usajobs').has_key).toBe(true);
  expect(JSON.stringify(after)).not.toContain('secret-value-123');

  //a search of a keyed feed with no key says what to do, instead of searching
  await window.evaluate(() => window.api.sources.setKeys({ usajobs_key: '' }));
  const failure = await window.evaluate(async () => {
    const res = await window.api.connectors.search({ keywords: ['analyst'], source: 'usajobs', limit: 10, offset: 0, work_mode: 'Any' });
    return res?.error?.message || '';
  });
  expect(failure).toMatch(/key/i);
});

test('pasting a LinkedIn or Indeed link explains how to get the employer’s own link', async ({ window }) => {
  const message = await window.evaluate(async () => {
    const res = await window.api.connectors.link('https://www.linkedin.com/jobs/view/123456');
    return res?.error?.message || '';
  });
  expect(message).toMatch(/company/i);
  expect(message).toMatch(/LinkedIn/);
});

test('the omnibox runs commands by name, and an old listing is flagged', async ({ window }) => {
  await window.locator('#omnibox-input').focus();
  await window.keyboard.type('tailored');
  const option = window.locator('#omnibox-panel .omnibox-option', { hasText: 'Tailored resumes' });
  await expect(option).toBeVisible();
  await window.keyboard.press('ArrowDown');
  await option.click();
  await expect(window.locator('#view-library')).toBeVisible();

  const old = await window.evaluate(() => window.Hints.stale({ updated_at: '2025-01-01T00:00:00Z' }));
  expect(old).toMatch(/over a year/);
});

test('a saved listing whose pay changed says so on its result row', async ({ window }) => {
  //the saved job as the list returns it (importing a listing reads the board, so the list is staged instead)
  await window.evaluate(() => {
    window.api.jobs.list = async () => [{ id: 501, source: 'greenhouse', board: 'acme', external_id: '1001', position_title: 'Data Engineer 1',
      company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid', pay_min: 120000, pay_max: 150000 }];
    window.dispatchEvent(new CustomEvent('fistbump:jobs', { detail: {} }));
  });
  await stageSearch(window, result([posting(1, { pay_min: 140000, pay_max: 170000 }), posting(2)]));
  await search(window, 'engineer');
  const row = window.locator('#result-list .result', { hasText: 'Data Engineer 1' });
  await expect(row.locator('.result-saved')).toBeVisible();
  await expect(row.locator('.result-changed')).toHaveAttribute('title', /Pay is now \$140k.\$170k, was \$120k.\$150k/);
  await expect(window.locator('#result-list .result', { hasText: 'Data Engineer 2' }).locator('.result-changed')).toHaveCount(0);
});

test('batch deletion names linked applications and removes them only after confirmation', async ({ window }) => {
  const records = await window.evaluate(async () => {
    const app = window.FistBumpAPI;
    await app.resume.putProfile({full_name: 'Ada Lovelace'});
    const tracked = await app.jobs.create({source: 'manual', company_name: 'Acme', position_title: 'Tracked Analyst'});
    const plain = await app.jobs.create({source: 'manual', company_name: 'Acme', position_title: 'Saved Analyst'});
    const application = await app.applications.create({job_id: tracked.id, status: 'Applied'});
    await app.jobs.archive(tracked.id, {archive_application: true});
    await app.jobs.trash(plain.id);
    return {application: application.id, ids: [tracked.id, plain.id]};
  });
  await window.evaluate(() => { location.hash = '#/list'; });
  await window.getByRole('tab', {name: /Closed/}).click();
  await window.getByRole('checkbox', {name: 'Select Tracked Analyst', exact: true}).check();
  await window.getByRole('checkbox', {name: 'Select Saved Analyst', exact: true}).check();
  await window.locator('.jl3-bulk').getByRole('button', {name: 'Delete now'}).click();
  const dialog = window.getByRole('dialog', {name: 'Delete jobs'});
  await expect(dialog).toContainText('1 linked Tracker application');
  await expect(dialog).toContainText('Tracked Analyst at Acme');
  await dialog.getByRole('button', {name: 'Cancel'}).click();
  await expect(dialog).toBeHidden();
  await expect(window.locator('.jl3-bulk b')).toHaveText('2 selected');
  await window.locator('.jl3-bulk').getByRole('button', {name: 'Delete now'}).click();
  await dialog.getByRole('button', {name: 'Delete jobs and applications'}).click();
  await expect(window.getByRole('checkbox', {name: 'Select Tracked Analyst', exact: true})).toHaveCount(0);
  await expect(window.getByRole('checkbox', {name: 'Select Saved Analyst', exact: true})).toHaveCount(0);
  const removed = await window.evaluate(async ({application, ids}) => {
    const apps = await window.api.applications.list({archived: 'include'});
    const jobs = await Promise.all(ids.map(id => window.api.jobs.get(id)));
    return {application: apps.some(record => record.id === application), jobs: jobs.map(job => job.error?.code)};
  }, records);
  expect(removed).toEqual({application: false, jobs: ['not_found', 'not_found']});
});

test('search results start their card-feed animation only after the results pane is visible', async ({ window }) => {
  await stageSearch(window, result(Array.from({ length: 3 }, (_, i) => posting(i + 1))));
  await window.evaluate(() => {
    window.__resultMotionHidden = [];
    window.__resultAnimationStarts = 0;
    document.addEventListener('animationstart', event => {
      if (event.animationName === 'card-feed-in' && event.target.classList.contains('result')) window.__resultAnimationStarts++;
    }, true);
    const stagger = window.UI.stagger;
    window.UI.stagger = (parent, ...args) => {
      if (parent.id === 'result-list') window.__resultMotionHidden.push(document.getElementById('state-results').hidden);
      return stagger(parent, ...args);
    };
  });
  await search(window, 'data engineer');
  await expect(window.locator('#result-list .result')).toHaveCount(3);
  await window.waitForFunction(() => window.__resultAnimationStarts >= 3);
  const hidden = await window.evaluate(() => window.__resultMotionHidden);
  expect(hidden.length).toBeGreaterThan(0);
  expect(hidden.every(value => value === false)).toBe(true);
  expect(await window.evaluate(() => window.__resultAnimationStarts)).toBeGreaterThanOrEqual(3);
});

test('pagination acknowledges fetched and kept pages and feeds the incoming cards', async ({ window }) => {
  const rows = Array.from({ length: 21 }, (_, i) => posting(i + 1));
  await window.evaluate(rows => {
    const page = postings => ({ postings, matched: 21, boards_searched: 1, boards_total: 1, postings_scanned: 21, errors: [] });
    window.__releasePage = null;
    window.api.connectors.search = ({ offset = 0 } = {}) => {
      if (offset === 0) return Promise.resolve(page(rows.slice(0, 20)));
      return new Promise(resolve => { window.__releasePage = () => resolve(page(rows.slice(20))); });
    };
  }, rows);
  await search(window, 'data engineer');
  await expect(window.locator('#result-list .result')).toHaveCount(20);
  await window.waitForTimeout(700); //let the first page's entrance finish before measuring page motion
  await window.evaluate(() => {
    window.__pageAnimationStarts = 0;
    document.addEventListener('animationstart', event => {
      if (event.animationName === 'card-feed-in' && event.target.classList.contains('result')) window.__pageAnimationStarts++;
    }, true);
  });

  const fetched = await window.evaluate(() => {
    const next = [...document.querySelectorAll('#pager button')].find(button => button.textContent === 'Next');
    next.click();
    const pane = document.getElementById('results-pane');
    return { loading: pane.classList.contains('page-loading'), animation: getComputedStyle(pane, '::before').animationName,
      disabled: [...document.querySelectorAll('#pager button')].every(button => button.disabled) };
  });
  expect(fetched).toEqual({ loading: true, animation: 'page-loading-slide', disabled: true });
  await window.waitForFunction(() => Boolean(window.__releasePage));
  await window.evaluate(() => window.__releasePage());
  await expect(window.locator('#result-list .result')).toHaveCount(1);
  await window.waitForFunction(() => window.__pageAnimationStarts >= 1);
  await expect(window.locator('#results-pane')).not.toHaveClass(/page-loading/);
  await window.waitForTimeout(500);

  await window.evaluate(() => { window.__pageAnimationStarts = 0; });
  const cached = await window.evaluate(() => {
    const previous = [...document.querySelectorAll('#pager button')].find(button => button.textContent === 'Previous');
    previous.click();
    const pane = document.getElementById('results-pane');
    return { loading: pane.classList.contains('page-loading'), animation: getComputedStyle(pane, '::before').animationName };
  });
  expect(cached).toEqual({ loading: true, animation: 'page-loading-slide' });
  await expect(window.locator('#result-list .result')).toHaveCount(20);
  await window.waitForFunction(() => window.__pageAnimationStarts >= 1);
  await expect(window.locator('#results-pane')).not.toHaveClass(/page-loading/);
});

test('a newer search supersedes a cached entrance wait', async ({ window }) => {
  const alpha = result([posting(1, { position_title: 'Alpha role' })]);
  const beta = result([posting(2, { position_title: 'Beta role' })]);
  await window.evaluate(({ alpha, beta }) => {
    window.api.connectors.search = async query => {
      const keywords = String(query.keywords?.[0] || query.keywords || '').toLowerCase();
      return keywords.includes('beta') ? beta : alpha;
    };
  }, { alpha, beta });
  await search(window, 'alpha');
  await expect(window.locator('#result-list .result-open').first()).toContainText('Alpha role');
  const submit = text => window.evaluate(text => {
    document.getElementById('search-keywords').value = text;
    document.getElementById('search-form').requestSubmit();
  }, text);
  await submit('alpha'); //kept answer: its skeleton waits 520ms before the entrance
  await window.waitForTimeout(50);
  await submit('beta');
  await expect(window.locator('#result-list .result-open').first()).toContainText('Beta role');
  await window.waitForTimeout(800); //the superseded cached wait must not paint Alpha over Beta
  await expect(window.locator('#result-list .result-open').first()).toContainText('Beta role');
});

test('a new search clears an invalidated page loading indicator', async ({ window }) => {
  const rows = Array.from({ length: 21 }, (_, i) => posting(i + 1));
  const beta = result([posting(99, { position_title: 'Beta role' })]);
  await window.evaluate(({ rows, beta }) => {
    const page = postings => ({ postings, matched: 21, boards_searched: 1, boards_total: 1, postings_scanned: 21, errors: [] });
    window.__releasePage = null;
    window.api.connectors.search = ({ offset = 0, keywords = [] } = {}) => {
      const q = String(keywords?.[0] || keywords || '').toLowerCase();
      if (q.includes('beta')) return Promise.resolve(beta);
      if (offset === 0) return Promise.resolve(page(rows.slice(0, 20)));
      return new Promise(resolve => { window.__releasePage = () => resolve(page(rows.slice(20))); });
    };
  }, { rows, beta });
  await search(window, 'alpha');
  await expect(window.locator('#result-list .result')).toHaveCount(20);
  await window.waitForTimeout(700);
  const loading = await window.evaluate(() => {
    const next = [...document.querySelectorAll('#pager button')].find(button => button.textContent === 'Next');
    next.click();
    return document.getElementById('results-pane').classList.contains('page-loading');
  });
  expect(loading).toBe(true);
  await window.waitForFunction(() => Boolean(window.__releasePage));
  await window.evaluate(() => {
    document.getElementById('search-keywords').value = 'beta';
    document.getElementById('search-form').requestSubmit();
  });
  await expect(window.locator('#result-list .result-open').first()).toContainText('Beta role');
  await expect(window.locator('#results-pane')).not.toHaveClass(/page-loading/);
  await window.evaluate(() => window.__releasePage());
  await window.waitForTimeout(100);
  await expect(window.locator('#result-list .result-open').first()).toContainText('Beta role');
  await expect(window.locator('#results-pane')).not.toHaveClass(/page-loading/);
});
