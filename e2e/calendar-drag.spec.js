const { test, expect } = require('./fixtures');

// The calendar sheet settles in with a short scale animation; drag targets are measured from
// the live geometry, so the test waits for the sheet to stop moving before it points at anything.
// It also waits for the route's view transition to be over: while one is in flight the platform
// keeps the page underneath out of hit-testing entirely — a press lands on nothing, with or without
// pointer-events on the transition's pseudos (verified on about:blank, no app CSS involved).
// data-vt clears the moment the transition finishes, and the page is hit-testable again in that
// same frame, so waiting for it is waiting for the page to accept a press.
const openWeek = async window => {
  await window.evaluate(() => window.App.go('calendar'));
  await window.waitForFunction(() => {
    const sheet = document.querySelector('.cal3-sheet');
    return sheet && getComputedStyle(sheet).transform === 'none' && !document.documentElement.dataset.vt;
  });
};

// Picking a time range by dragging: pressing and dragging down a day column selects the exact
// start and end of a new plan (snapped to quarter hours) and opens the plan form with both
// times. A plain click still plans the hour it landed on, and the drag's trailing click must
// not also open the form for a single hour.
test('calendar: drag down a day column picks the start and end and opens the plan form', async ({ window }) => {
  await openWeek(window);
  const col = window.locator('.cal3-col').first();
  const slot = i => col.locator('.cal3-slot').nth(i); //slots start at 07:00, so nth(2) is the 9 o'clock hour
  await expect(slot(2)).toBeVisible();

  //press at the middle of the 9 o'clock slot (9:30), drag to the middle of the 12 o'clock slot (12:30)
  const from = await slot(2).boundingBox();
  const to = await slot(5).boundingBox();
  const x = from.x + from.width / 2;
  await window.mouse.move(x, from.y + from.height / 2);
  await window.mouse.down();
  await window.mouse.move(x, to.y + to.height / 2, { steps: 12 });
  await expect(window.locator('.cal3-drag')).toBeVisible();
  await window.mouse.up();
  await expect(window.locator('.cal3-drag')).toHaveCount(0); //the selection goes with the form

  const dialog = window.locator('dialog.plan-dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('#plan-time')).toHaveValue('09:30');
  await expect(dialog.locator('#plan-end-time')).toHaveValue('12:30');
  await expect(dialog.locator('#plan-date')).toHaveValue(/^\d{4}-\d{2}-\d{2}$/);

  //cancel leaves nothing behind
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toHaveCount(0);
});

test('calendar: a plain click on a slot still plans the hour it landed on', async ({ window }) => {
  await openWeek(window);
  const slot = window.locator('.cal3-col').first().locator('.cal3-slot').nth(2);
  await expect(slot).toBeVisible();
  await slot.click();
  const dialog = window.locator('dialog.plan-dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('#plan-time')).toHaveValue('09:00');
  await expect(dialog.locator('#plan-end-time')).toHaveValue('10:00');
});

test('calendar: dragging back up picks the range too, and a drag that stays in one quarter hour is a click', async ({ window }) => {
  await openWeek(window);
  const col = window.locator('.cal3-col').first();
  const slot = i => col.locator('.cal3-slot').nth(i);
  await expect(slot(5)).toBeVisible();

  //press low (12:30) and drag up to 10:30: the range is 10:30 to 12:30 whichever way it was dragged
  const low = await slot(5).boundingBox();
  const high = await slot(3).boundingBox();
  const x = low.x + low.width / 2;
  await window.mouse.move(x, low.y + low.height / 2);
  await window.mouse.down();
  await window.mouse.move(x, high.y + high.height / 2, { steps: 12 });
  await window.mouse.up();
  const dialog = window.locator('dialog.plan-dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('#plan-time')).toHaveValue('10:30');
  await expect(dialog.locator('#plan-end-time')).toHaveValue('12:30');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toHaveCount(0);

  //a few pixels of jitter inside the same quarter hour is still a plain click on that hour
  const jitter = await slot(4).boundingBox(); //11:00-12:00, high enough to stay inside the scroll box
  await window.mouse.move(x, jitter.y + jitter.height / 2);
  await window.mouse.down();
  await window.mouse.move(x + 2, jitter.y + jitter.height / 2 + 4, { steps: 2 });
  await window.mouse.up();
  await expect(dialog).toBeVisible();
  await expect(dialog.locator('#plan-time')).toHaveValue('11:00');
  await expect(dialog.locator('#plan-end-time')).toHaveValue('12:00');
});
