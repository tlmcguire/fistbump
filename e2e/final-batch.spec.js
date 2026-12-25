const { test, expect } = require('./fixtures');

// Items 125, 126, 128, 130, 132.
test('demo seed/clear, batch queue, tracks and layouts work end to end', async ({ window }) => {
  const res = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme', raw_text: 'Go' });
    const seeded = await window.api.demo.seed();
    const cleared = await window.api.demo.clear();
    const queued = await window.api.batchQueue.create({ job_ids: [job.id], kind: 'fit' });
    const decided = await window.api.batchQueue.decide(queued.items[0].id, { decision: 'accept' });
    const track = await window.api.conceptTracks.create({ name: 'Backend', search_ids: [] });
    const layouts = await window.api.resumeLayouts.list();
    return { seeded, cleared, decided, track, layouts };
  });
  expect(res.seeded.jobs).toHaveLength(2);
  expect(res.cleared.removed).toBe(2);
  expect(res.decided.decision).toBe('accept');
  expect(res.track.name).toBe('Backend');
  expect(res.layouts.length).toBeGreaterThan(0);
});
