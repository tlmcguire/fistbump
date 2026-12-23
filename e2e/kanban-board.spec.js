const { test, expect } = require('./fixtures');

// Item 75: the Tracker's Board view. One column per stage; moving a card by drag or by keyboard
// goes through the same update path as the table's stage select, so the activity log records it.

async function seed(window) {
  return window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Okafor', email: 'ada@example.com', summary: 'Analyst.' });
    const made = {};
    for (const [key, company, title] of [['acme', 'Acme', 'Data Analyst'], ['bloom', 'Bloomberry', 'Platform Engineer']]) {
      const job = await window.api.jobs.create({ source: 'manual', position_title: title, company_name: company });
      made[key] = (await window.api.applications.create({ job_id: job.id })).id;
    }
    await window.api.applications.update(made.bloom, { next_step_date: '2020-01-02' });
    return made;
  });
}

const openBoard = async window => {
  await window.evaluate(() => { window.App.go('tracker'); });
  await window.getByRole('radio', { name: 'Board' }).click();
  await expect(window.locator('.tr3-board')).toBeVisible();
};

const statusOf = (window, id) => window.evaluate(id => window.api.applications.list({ archived: 'include' }).then(rows => rows.find(a => a.id === id).status), id);
const kinds = (window, id) => window.evaluate(id => window.api.applications.events(id), id);

test('the board has a column per stage with counts, due markers and an open link', async ({ window }) => {
  const ids = await seed(window);
  await openBoard(window);

  await expect(window.locator('.tr3-col')).toHaveCount(5);
  await expect(window.locator('.tr3-col[data-stage="Saved"] .tr3-col-count')).toHaveText('2');
  await expect(window.locator('.tr3-col[data-stage="Applied"] .tr3-col-count')).toHaveText('0');
  await expect(window.locator('.tr3-col[data-stage="Applied"] .tr3-col-empty')).toBeVisible();

  const bloom = window.locator(`.tr3-card[data-id="${ids.bloom}"]`);
  await expect(bloom).toContainText('Bloomberry');
  await expect(bloom).toContainText('Platform Engineer');
  await expect(bloom).toContainText('2020-01-02');
  await expect(bloom.locator('.tr3-due-flag')).toHaveText('Overdue');
  await expect(window.locator(`.tr3-card[data-id="${ids.acme}"] .tr3-due-flag`)).toHaveCount(0);

  await bloom.getByRole('button', { name: /Open application/ }).click();
  await expect(window.locator('.app')).toHaveAttribute('data-route', 'job');
});

test('dragging a card to another column moves the stage and logs it', async ({ window }) => {
  const ids = await seed(window);
  await openBoard(window);

  await window.locator(`.tr3-card[data-id="${ids.acme}"]`).dragTo(window.locator('.tr3-col[data-stage="Applied"]'));
  await expect(window.locator(`.tr3-col[data-stage="Applied"] .tr3-card[data-id="${ids.acme}"]`)).toBeVisible();
  await expect(window.locator('.tr3-col[data-stage="Saved"] .tr3-col-count')).toHaveText('1');

  expect(await statusOf(window, ids.acme)).toBe('Applied');
  const events = await kinds(window, ids.acme);
  expect(events.filter(e => e.kind === 'status').map(e => e.detail)).toEqual(['Saved → Applied']);
});

test('a card moves with the keyboard: arrows, Shift+arrow and the Move to menu', async ({ window }) => {
  const ids = await seed(window);
  await openBoard(window);

  const body = id => window.locator(`.tr3-card[data-id="${id}"] .tr3-card-body`);
  await body(ids.acme).focus();

  //Shift + Right: Saved -> Applied, and focus stays on the card in its new column
  await window.keyboard.press('Shift+ArrowRight');
  await expect(window.locator(`.tr3-col[data-stage="Applied"] .tr3-card[data-id="${ids.acme}"]`)).toBeVisible();
  await expect(body(ids.acme)).toBeFocused();
  await expect(window.locator('.resume-status').first()).toContainText('Moved Acme to Applied');
  await window.keyboard.press('Shift+ArrowRight');
  await expect(window.locator(`.tr3-col[data-stage="Interviewing"] .tr3-card[data-id="${ids.acme}"]`)).toBeVisible();
  await window.keyboard.press('Shift+ArrowLeft');
  await expect(window.locator(`.tr3-col[data-stage="Applied"] .tr3-card[data-id="${ids.acme}"]`)).toBeVisible();
  expect(await statusOf(window, ids.acme)).toBe('Applied');

  //plain arrows move focus between cards and columns without changing anything
  await window.keyboard.press('ArrowLeft');
  await expect(body(ids.bloom)).toBeFocused();
  expect(await statusOf(window, ids.bloom)).toBe('Saved');

  //the Move to… menu on a card
  await window.locator(`.tr3-card[data-id="${ids.bloom}"] .tr3-card-move`).selectOption('Offered');
  await expect(window.locator(`.tr3-col[data-stage="Offered"] .tr3-card[data-id="${ids.bloom}"]`)).toBeVisible();
  await expect(body(ids.bloom)).toBeFocused();

  //the activity log recorded each step, in order, exactly as the table would
  const details = (await kinds(window, ids.acme)).filter(e => e.kind === 'status').map(e => e.detail);
  expect(details).toEqual(['Saved → Applied', 'Applied → Interviewing', 'Interviewing → Applied']);
  expect((await kinds(window, ids.bloom)).filter(e => e.kind === 'status').map(e => e.detail)).toEqual(['Saved → Offered']);
});

test('the board honours search and the stage chips, and the choice is remembered', async ({ window }) => {
  await seed(window);
  await openBoard(window);

  await window.locator('.jl3-filter').fill('Bloomberry');
  await expect(window.locator('.tr3-card')).toHaveCount(1);
  await window.locator('.jl3-filter').fill('');
  await expect(window.locator('.tr3-card')).toHaveCount(2);

  await window.locator('.tr3-stage[data-stage="Saved"]').click();
  await expect(window.locator('.tr3-col')).toHaveCount(1);
  await window.locator('.tr3-stage[data-stage="Saved"]').click();
  await expect(window.locator('.tr3-col')).toHaveCount(5);

  expect(await window.evaluate(() => window.Prefs.get('trackerView'))).toBe('board');
});

test('the table still works: toggling back, and the stage select records the same log entry', async ({ window }) => {
  const ids = await seed(window);
  await openBoard(window);
  await window.getByRole('radio', { name: 'Table' }).click();
  await expect(window.locator('.tr3-board')).toHaveCount(0);
  await expect(window.locator('.tr3-table tbody tr[data-id]')).toHaveCount(2);

  await window.locator(`tr[data-id="${ids.acme}"] .tr3-stage-select`).selectOption('Applied');
  await expect.poll(() => statusOf(window, ids.acme)).toBe('Applied');
  const details = (await kinds(window, ids.acme)).filter(e => e.kind === 'status').map(e => e.detail);
  expect(details).toEqual(['Saved → Applied']);

  //the board shows the table's change
  await window.getByRole('radio', { name: 'Board' }).click();
  await expect(window.locator(`.tr3-col[data-stage="Applied"] .tr3-card[data-id="${ids.acme}"]`)).toBeVisible();
});
