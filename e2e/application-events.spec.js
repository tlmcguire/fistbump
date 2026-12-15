const { test, expect } = require('./fixtures');

// Item 34: every application keeps a timestamped story. Events are written server-side in the
// same transaction as the change, the log is append-only, and the tracker timeline shows it.

// Creates one manual job with an application on it and returns the application id. A fresh
// backend has no profile, and an application needs one, so the profile comes first.
const newApplication = async window => window.evaluate(async () => {
  await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
  const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: 'Acme' });
  const app = await window.api.applications.create({ job_id: job.id });
  return app.id;
});

test('stage moves and notes accumulate as an ordered timeline', async ({ window }) => {
  const appId = await newApplication(window);

  // Two stage moves and a note, one edit at a time the way the tracker saves them.
  await window.evaluate(async appId => {
    await window.api.applications.update(appId, { status: 'Applied' });
    await window.api.applications.update(appId, { notes: 'Referral from a friend' });
    await window.api.applications.update(appId, { status: 'Interviewing' });
  }, appId);

  const events = await window.evaluate(appId => window.api.applications.events(appId), appId);
  expect(events.map(e => e.kind)).toEqual(['created', 'status', 'notes', 'status']);
  expect(events[1].detail).toBe('Saved → Applied');
  expect(events[2].detail).toBe('Referral from a friend');
  expect(events[3].detail).toBe('Applied → Interviewing');
  // Server time on every event, and the ids climb with time (the log is append-only).
  for (const e of events) expect(e.created_at).toBeTruthy();
  expect(events[0].id < events[3].id).toBe(true);
});

test('bulk moves tag every application with one batch', async ({ window }) => {
  const ids = await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const made = [];
    for (const company of ['Acme', 'Bloomberry']) {
      const job = await window.api.jobs.create({ source: 'manual', position_title: 'Analyst', company_name: company });
      const app = await window.api.applications.create({ job_id: job.id });
      made.push(app.id);
    }
    return made;
  });

  await window.evaluate(ids => window.api.applications.bulkStatus(ids, 'Applied'), ids);

  const lastOf = async id => {
    const events = await window.evaluate(id => window.api.applications.events(id), id);
    return events[events.length - 1];
  };
  const first = await lastOf(ids[0]);
  const second = await lastOf(ids[1]);
  for (const last of [first, second]) {
    expect(last.kind).toBe('status');
    expect(last.detail).toBe('moved to Applied');
    expect(last.batch_id).toBeTruthy();
  }
  // One bulk operation: both applications carry the same batch id.
  expect(first.batch_id).toBe(second.batch_id);
});

test('the tracker timeline shows the story in order', async ({ window }) => {
  const appId = await newApplication(window);
  await window.evaluate(async appId => {
    await window.api.applications.update(appId, { status: 'Applied' });
    await window.api.applications.update(appId, { notes: 'Referral from a friend' });
    await window.api.applications.update(appId, { status: 'Interviewing' });
  }, appId);

  await window.evaluate(() => { window.App.go('tracker'); });
  await window.waitForSelector(`tr[data-id="${appId}"]`);

  // Open the history for the row; the timeline row appears under it.
  await window.locator(`tr[data-id="${appId}"] button[aria-label^="Show the activity history"]`).click();
  const timeline = window.locator(`tr.tr3-timeline-row[data-for="${appId}"]`);
  await timeline.waitFor();
  const text = await timeline.innerText();
  expect(text).toContain('Created');
  expect(text).toContain('Saved → Applied');
  expect(text).toContain('Referral from a friend');
  expect(text).toContain('Applied → Interviewing');
  // Relative dates read as time, not raw stamps.
  expect(text).toMatch(/ago|just now/);

  // Closing it removes the timeline row again.
  await window.locator(`tr[data-id="${appId}"] button[aria-label^="Hide the activity history"]`).click();
  await expect(timeline).toHaveCount(0);
});