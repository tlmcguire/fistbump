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
