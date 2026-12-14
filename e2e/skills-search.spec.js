const { test, expect } = require('./fixtures');

// A skill-first search: the query carries the required skills, each result says how many of them
// the posting names, and the filter chip takes the requirement off and searches again. The backend
// filtering is proven by the Go tests; this covers the wiring a user actually sees.

const base = n => ({
  source: 'greenhouse', board: 'acme', external_id: String(2000 + n),
  position_title: `Platform Engineer ${n}`, company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  pay_min: 120000, pay_max: 150000, updated_at: new Date().toISOString(),
  raw_text: `Platform Engineer ${n}\n\nRequirements:\n- Experience with Rust\n- Experience with Kubernetes\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${2000 + n}`,
});

async function stageSkillSearch(window, postings) {
  await window.evaluate(rows => {
    window.__queries = [];
    window.api.connectors.search = query => {
      window.__queries.push(query);
      return Promise.resolve({
        postings: rows, matched: rows.length, boards_searched: 1, boards_total: 1,
        postings_scanned: rows.length, errors: [],
      });
    };
  }, postings);
  await window.evaluate(() => window.App.openTab('tab-find'));
  //The Find view loads on demand; wait until it is mounted so its form handlers are bound.
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.evaluate(() => { document.getElementById('search-skills').value = 'rust, kubernetes'; });
}

test('a required-skill search sends the skills, shows how many a posting names, and the chip removes them', async ({ window }) => {
  await stageSkillSearch(window, [{ ...base(1), skills_named: 2 }, { ...base(2), skills_named: 2 }]);
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');

  //the query carries the required skills and the default scope
  const query = await window.evaluate(() => window.__queries[0]);
  expect(query.skills).toEqual(['rust', 'kubernetes']);
  expect(query.skills_scope).toBe('required');

  //results say the posting names all of them
  await expect(window.locator('#result-list .result')).toHaveCount(2);
  await expect(window.locator('.signal[data-kind="skills"]').first()).toHaveText('All skills named');

  //the filter chip names the requirement, and its x searches again without it
  await expect(window.locator('#result-filters')).toContainText('Requires rust, kubernetes');
  await window.locator('#result-filters .filter-chip').first().locator('.filter-chip-x').click();
  await expect.poll(() => window.evaluate(() => window.__queries.length)).toBe(2);
  const second = await window.evaluate(() => window.__queries[1]);
  expect(second.skills).toBeUndefined();
  expect(second.skills_scope).toBeUndefined();
});

test('the any scope keeps partial matches and the pill counts the skills named', async ({ window }) => {
  await stageSkillSearch(window, [{ ...base(1), skills_named: 2 }, { ...base(2), skills_named: 1 }]);
  await window.evaluate(() => { document.getElementById('search-skills-scope').value = 'any'; });
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');

  const query = await window.evaluate(() => window.__queries[0]);
  expect(query.skills).toEqual(['rust', 'kubernetes']);
  expect(query.skills_scope).toBe('any');

  await expect(window.locator('#result-list .result')).toHaveCount(2);
  const pills = window.locator('.signal[data-kind="skills"]');
  await expect(pills.first()).toHaveText('All skills named');
  await expect(pills.nth(1)).toHaveText('1 of 2 skills');
});

test('a search with no keywords still runs when skills are required', async ({ window }) => {
  await stageSkillSearch(window, [{ ...base(1), skills_named: 2 }]);
  //no keywords: the backend accepts a skills-only search
  await window.locator('#search-keywords').fill('');
  await window.locator('#search-keywords').press('Enter');
  await expect(window.locator('#result-list .result')).toHaveCount(1);
  const query = await window.evaluate(() => window.__queries[0]);
  expect(query.skills).toEqual(['rust', 'kubernetes']);
  expect(query.keywords).toEqual([]);
});