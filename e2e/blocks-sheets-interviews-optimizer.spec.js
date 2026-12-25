const { test, expect } = require('./fixtures');

// Items 119-122: cover-letter blocks, Sheets import, interview scheduling, query optimizer.
test('blocks assemble, sheets import applies, interview schedules, optimizer suggests', async ({ window }) => {
  const res = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go' });
    const app = await window.api.applications.create({ job_id: job.id, status: 'Interviewing' });
    const draft = await window.api.drafts.create(job.id, { kind: 'cover_letter', generate: true, mode: 'rules' });
    await window.api.draftBlocks.create({ draft_id: draft.id, kind: 'greeting', text: 'Dear Acme team,' });
    await window.api.draftBlocks.create({ draft_id: draft.id, kind: 'pitch', text: 'I build Go services.' });
    const assembled = await window.api.draftBlocks.assemble(draft.id);
    const sheets = await window.api.sheets.import({ source: 'sheets', format: 'csv', data: 'Company,Position,Status\nBeta,Designer,Applied', apply: true });
    const start = new Date(Date.now() + 48 * 3600e3).toISOString();
    await window.api.interviews.create(app.id, { starts_at: start, timezone: 'America/New_York', duration_minutes: 45, label: 'Final round' });
    const next = await window.api.interviews.next();
    await window.api.savedSearches.create({ name: 'Go roles', query: { keywords: ['go', 'backend', 'distributed'] } });
    const opt = await window.api.optimizer.suggest();
    return { assembled, sheets, next, opt };
  });
  expect(res.assembled.content).toContain('Dear Acme team,');
  expect(res.sheets.imported).toBe(1);
  expect(res.next.interview.timezone).toBe('America/New_York');
  expect(res.opt.suggestions[0].variants).toContain('backend distributed');
});
