const { test, expect } = require('./fixtures');

// Item 48: a recruiter reply proposes a stage move with its evidence; nothing changes until the user accepts.
const reply = body => `From: Sam Lee <sam@acme.example>\r\nSubject: Re: your application\r\nContent-Type: text/plain\r\n\r\n${body}\r\n`;

async function seed(window) {
  return window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Engineer.' });
    const job = await window.api.jobs.create({ source: 'manual', position_title: 'Backend Engineer', company_name: 'Acme' });
    return (await window.api.applications.create({ job_id: job.id, status: 'Applied' })).id;
  });
}
const open = (window, text) => window.evaluate(t => window.AlertImport.open(new File([t], 'reply.eml', { type: 'message/rfc822' })), text);

test('a clear interview invite proposes Interviewing and applies only on accept', async ({ window }) => {
  const id = await seed(window);
  await open(window, reply('Hi Ada, thanks for applying to Acme. We would like to schedule an interview with you.'));
  const panel = window.locator('.alert-import-stage');
  await expect(panel).toContainText('an interview invitation');
  await expect(panel).toContainText('schedule an interview');

  // reading changed nothing
  expect((await window.evaluate(i => window.FistBumpAPI.applications.get(i), id)).status).toBe('Applied');

  await panel.getByRole('button', { name: 'Move stage' }).click();
  await expect(panel).toContainText('Moved to Interviewing');
  expect((await window.evaluate(i => window.FistBumpAPI.applications.get(i), id)).status).toBe('Interviewing');
  const log = await window.evaluate(i => window.FistBumpAPI.applications.events(i), id);
  expect(log.some(e => e.kind === 'email_suggestion' && e.detail.includes('schedule an interview'))).toBe(true);
});

test('mixed signals say needs review and propose no stage', async ({ window }) => {
  const id = await seed(window);
  await open(window, reply('Acme update: unfortunately the role was filled, but we would like to schedule a call about other roles.'));
  const panel = window.locator('.alert-import-stage');
  await expect(panel).toContainText('Needs review');
  await expect(panel.getByLabel('Move to stage')).toHaveValue('');
  await expect(panel.getByRole('button', { name: 'Move stage' })).toBeDisabled();
  expect((await window.evaluate(i => window.FistBumpAPI.applications.get(i), id)).status).toBe('Applied');
});
