const { test, expect } = require('./fixtures');

// Items 104 and 117: deterministic more-like-this and per-task model routing.
test('more-like ranks saved jobs and routing falls back to the default', async ({ window }) => {
  const res = await window.evaluate(async () => {
    await window.api.jobs.create({ source: 'manual', position_title: 'Senior Backend Engineer', company_name: 'Acme', raw_text: 'Go' });
    await window.api.jobs.create({ source: 'manual', position_title: 'Senior Frontend Engineer', company_name: 'Beta', raw_text: 'JS' });
    const more = await window.api.jobs.moreLike({ position_title: 'Senior Backend Engineer', company_name: 'Acme' });
    const routing = await window.api.modelRouting.get();
    return { more, routing };
  });
  expect(res.more.similar[0].company_name).toBe('Acme');
  expect(res.routing.triage).toBe(res.routing.default);
});

test('model routing tasks each get their own settings row', async ({ window }) => {
  await window.evaluate(() => { location.hash = '#/jobs/settings/ai'; });
  await expect(window.locator('#model-routing label')).toHaveCount(3);

  const rows = await window.locator('#model-routing label').evaluateAll(labels => labels.map(label => {
    const rect = label.getBoundingClientRect();
    return { text: label.querySelector('select').getAttribute('aria-label'), top: rect.top, width: rect.width };
  }));
  expect(rows.map(row => row.text)).toEqual([
    'Question suggestions model',
    'Tailoring model',
    'Drafts model',
  ]);
  expect(rows[0].top).toBeLessThan(rows[1].top);
  expect(rows[1].top).toBeLessThan(rows[2].top);
  expect(rows.every(row => row.width > 0)).toBe(true);
});
