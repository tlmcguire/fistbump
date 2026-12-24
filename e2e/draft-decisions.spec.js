const { test, expect } = require('./fixtures');

// Item 107: accept/reject decisions on drafts bias the tone of future drafts.
test('record a draft decision from the API and bias the next tone', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    const draft = await window.api.drafts.create(job.id, { kind: 'thank_you', generate: true, mode: 'rules' });
    return { job: job.id, draft: draft.id };
  });
  const rejected = await window.evaluate(async ({ job, draft }) => {
    await window.api.drafts.decide(draft, { decision: 'reject' });
    await window.api.drafts.decide(draft, { decision: 'reject' });
    return (await window.api.drafts.create(job, { kind: 'thank_you', generate: true, mode: 'rules' })).content;
  }, ids);
  // Two rejects bias the next draft to the brief tone ("Dear"), not warm ("Hi").
  expect(rejected).toContain('Dear Acme team');
  expect(rejected).not.toContain('Thank you so much');
  const accepted = await window.evaluate(async ({ job, draft }) => {
    await window.api.drafts.decide(draft, { decision: 'accept' });
    await window.api.drafts.decide(draft, { decision: 'accept' });
    await window.api.drafts.decide(draft, { decision: 'accept' });
    return (await window.api.drafts.create(job, { kind: 'thank_you', generate: true, mode: 'rules' })).content;
  }, ids);
  expect(accepted).toContain('Hi Acme team');
});
