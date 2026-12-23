const { test, expect } = require('./fixtures');

// Item 82: two opt-in filters in the Find panel hide jobs already saved or already seen. The backend
// counting is proven by the Go tests; this covers what the person sees: the checkboxes, the query they
// send, "N hidden" with "Show them", the "Saved" tag that links to the job, and the filter chips.

const posting = (n, extra = {}) => ({
  source: 'greenhouse', board: 'acme', external_id: String(3000 + n),
  position_title: `Platform Engineer ${n}`, company_name: 'Acme', location: 'Boston, MA', work_mode: 'Hybrid',
  updated_at: new Date().toISOString(), raw_text: `Platform Engineer ${n}\n\nRequirements:\n- Rust\n`,
  listing_url: `https://boards.greenhouse.io/acme/jobs/${3000 + n}`, ...extra,
});

async function stage(window) {
  await window.evaluate(() => window.App.openTab('tab-find'));
  await window.evaluate(() => window.App.ensure('jobs'));
  await window.evaluate(rows => {
    window.__queries = [];
    window.api.connectors.search = query => {
      window.__queries.push(query);
      const hiding = Boolean(query.hide_saved || query.hide_seen);
      const out = hiding ? rows.slice(0, 2) : rows;
      return Promise.resolve({
        postings: out, matched: out.length, boards_searched: 1, boards_total: 1, postings_scanned: rows.length, errors: [],
        ...(hiding ? { hidden_saved: 2, hidden_seen: 1 } : {}),
      });
    };
    window.__opened = [];
    window.JobParser.openJob = id => window.__opened.push(id);
  }, [posting(1), posting(2, { saved_job_id: 41 }), posting(3), posting(4)]);
}

test('hiding is off until chosen, then the query, the count and "Show them" follow', async ({ window }) => {
  await stage(window);
  await window.locator('#search-keywords').fill('platform engineer');
  await window.locator('#search-keywords').press('Enter');

  //nothing is sent or hidden by default
  const first = await window.evaluate(() => window.__queries[0]);
  expect(first.hide_saved).toBeUndefined();
  expect(first.hide_seen).toBeUndefined();
  await expect(window.locator('#result-list .result')).toHaveCount(4);
  await expect(window.locator('#result-hidden')).toBeHidden();

  //an already-saved posting that is still shown carries a Saved tag that opens its job
  const chip = window.locator('#result-list .result-saved');
  await expect(chip).toHaveCount(1);
  await expect(chip).toHaveAttribute('role', 'link');
  await chip.click();
  expect(await window.evaluate(() => window.__opened)).toEqual([41]);

  //the two checkboxes live in the filter panel
  await window.locator('#filters-toggle').click();
  await window.locator('#search-hide-saved').check();
  await window.locator('#search-hide-seen').check();
  await window.locator('#search-keywords').press('Enter');
  await expect.poll(() => window.evaluate(() => window.__queries.length)).toBe(2);
  const second = await window.evaluate(() => window.__queries[1]);
  expect(second.hide_saved).toBe(true);
  expect(second.hide_seen).toBe(true);

  //the count says how many were left out, and the chips name the filters
  await expect(window.locator('#result-list .result')).toHaveCount(2);
  await expect(window.locator('#result-hidden')).toContainText('3 hidden');
  await expect(window.locator('#result-filters')).toContainText('Hiding saved jobs');
  await expect(window.locator('#result-filters')).toContainText('Hiding seen jobs');

  //Show them runs the search again with the filters off
  await window.locator('#result-hidden button').click();
  await expect.poll(() => window.evaluate(() => window.__queries.length)).toBe(3);
  const third = await window.evaluate(() => window.__queries[2]);
  expect(third.hide_saved).toBeUndefined();
  expect(third.hide_seen).toBeUndefined();
  await expect(window.locator('#result-list .result')).toHaveCount(4);
  await expect(window.locator('#result-hidden')).toBeHidden();
  await expect(window.locator('#search-hide-saved')).not.toBeChecked();
  await expect(window.locator('#search-hide-seen')).not.toBeChecked();
});
