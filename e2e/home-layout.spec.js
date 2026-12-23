const { test, expect } = require('./fixtures');

// Item 86: the customizable Home layout. Edit layout lists the cards with Move up, Move down, Pin and Hide, all
// operable from the keyboard and announced; the layout is one pref that survives a reload; Reset restores the
// default order; a card the saved layout has never seen shows up at its default place.

const DEFAULT = ['Greeting and next step', 'Pico', "Today's agenda", 'Search activity', 'Weekly goal', 'Next 7 days', 'Your jobs', 'New matches'];
const gridIds = window => window.evaluate(() =>
  [...document.querySelectorAll('.home3-grid > section')].map(s => s.className.match(/home3-(hero|scene|agenda|activity|goal|week|pipe|matches)\b/)?.[1]));

const openHome = async window => {
  await window.evaluate(async () => {
    await window.api.resume.putProfile({ full_name: 'Ada Test', email: 'ada@example.com', summary: 'Analyst.' });
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
};
const rowNames = window => window.locator('.home3-layout-list .home3-layout-name b').allInnerTexts();

test('hide, reorder by keyboard, reload keeps it, reset restores the default', async ({ window }) => {
  await openHome(window);
  // nothing changes until the person edits: the default order is today's layout (search activity is empty, so hidden)
  expect(await gridIds(window)).toEqual(['hero', 'scene', 'agenda', 'activity', 'goal', 'week', 'pipe', 'matches']);
  await expect(window.locator('.home3-layout')).toHaveCount(0);

  await window.locator('#home-layout-edit').click();
  await expect(window.getByRole('heading', { name: 'Edit Home layout' })).toBeFocused();
  expect(await rowNames(window)).toEqual(DEFAULT);
  await expect(window.locator('#home-layout-reset')).toBeDisabled();

  // reorder with the keyboard alone: Move down on "Next 7 days", announced with its new place
  const down = window.getByRole('button', { name: 'Move down, Next 7 days' });
  await down.focus();
  await window.keyboard.press('Enter');
  await expect(window.locator('.home3-layout [role=status], .home3-layout-host [role=status]').first()).toContainText('Moved Next 7 days to position 7 of 8');
  expect(await gridIds(window)).toEqual(['hero', 'scene', 'agenda', 'activity', 'goal', 'pipe', 'week', 'matches']);
  // focus stays on the same control after the move
  await expect(window.getByRole('button', { name: 'Move down, Next 7 days' })).toBeFocused();
  await window.keyboard.press('Enter');
  await expect(window.locator('.home3-layout-host [role=status]')).toContainText('Moved Next 7 days to position 8 of 8');
  // at the end the button is inactive and the focus moves to Move up
  await expect(window.getByRole('button', { name: 'Move up, Next 7 days' })).toBeFocused();

  // pin puts a card on top
  await window.getByRole('button', { name: 'Pin to top, New matches' }).click();
  await expect(window.locator('.home3-layout-host [role=status]')).toContainText('Pinned New matches to the top');
  expect(await gridIds(window)).toEqual(['matches', 'hero', 'scene', 'agenda', 'activity', 'goal', 'pipe', 'week']);

  // hide, then restore from the hidden list
  await window.getByRole('button', { name: 'Hide, Your jobs' }).click();
  await expect(window.locator('.home3-layout-host [role=status]')).toContainText('Hid Your jobs');
  expect(await gridIds(window)).toEqual(['matches', 'hero', 'scene', 'agenda', 'activity', 'goal', 'week']);
  await expect(window.locator('.home3-layout-hidden')).toContainText('Your jobs');
  // the greeting holds the page's heading, so it cannot be hidden
  await expect(window.getByRole('button', { name: 'Hide, Greeting and next step' })).toHaveCount(0);

  // reload keeps the layout, and the saved pref is one object
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
  expect(await gridIds(window)).toEqual(['matches', 'hero', 'scene', 'agenda', 'activity', 'goal', 'week']);
  const pref = await window.evaluate(() => JSON.parse(localStorage.getItem('fistbump.prefs')).homeLayout);
  expect(pref.hidden).toEqual(['pipe']);
  expect(pref.pinned).toEqual(['matches']);

  await window.locator('#home-layout-edit').click();
  await window.getByRole('button', { name: 'Restore, Your jobs' }).click();
  expect(await gridIds(window)).toEqual(['matches', 'hero', 'scene', 'agenda', 'activity', 'goal', 'pipe', 'week']);

  // reset restores the default order and empties the pref
  await window.locator('#home-layout-reset').click();
  expect(await gridIds(window)).toEqual(['hero', 'scene', 'agenda', 'activity', 'goal', 'week', 'pipe', 'matches']);
  expect(await window.evaluate(() => JSON.parse(localStorage.getItem('fistbump.prefs')).homeLayout))
    .toEqual({ order: [], hidden: [], pinned: [] });
  await expect(window.locator('#home-layout-done')).toBeFocused();
  await window.keyboard.press('Escape');
  await expect(window.locator('.home3-layout')).toHaveCount(0);
  await expect(window.locator('#home-layout-edit')).toBeFocused();
});

test('dragging a card by its grip reorders it', async ({ window }) => {
  await openHome(window);
  await window.locator('#home-layout-edit').click();
  const grip = window.locator('.home3-layout-row[data-card="matches"] .home3-layout-grip');
  const target = await window.locator('.home3-layout-row[data-card="week"]').boundingBox();
  const from = await grip.boundingBox();
  await window.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await window.mouse.down();
  await window.mouse.move(from.x + 4, target.y + 2, { steps: 6 });
  await window.mouse.up();
  expect(await gridIds(window)).toEqual(['hero', 'scene', 'agenda', 'activity', 'goal', 'matches', 'week', 'pipe']);
});

test('a card the saved layout has never seen appears at its default place, and unknown ids are ignored', async ({ window }) => {
  await openHome(window);
  // a layout saved before "Next 7 days" and "Your jobs" existed, with a card this version does not know
  await window.evaluate(() => {
    const prefs = JSON.parse(localStorage.getItem('fistbump.prefs') || '{}');
    prefs.homeLayout = { order: ['matches', 'removed-card', 'hero', 'scene', 'activity'], hidden: ['removed-card'], pinned: [] };
    localStorage.setItem('fistbump.prefs', JSON.stringify(prefs));
  });
  await window.reload();
  await window.evaluate(() => window.App.go('home'));
  await window.locator('.home3-week').waitFor();
  const ids = await gridIds(window);
  expect(ids.sort()).toEqual(['activity', 'agenda', 'goal', 'hero', 'matches', 'pipe', 'scene', 'week']);
  expect(ids.length).toBe(new Set(ids).size);
  // a card registered after the layout was saved is drawn at its default place and is listed in the editor
  await window.evaluate(() => {
    window.HomeLayout.register({ id: 'extra', label: 'Extra card', after: 'week', build: () => {
      const s = document.createElement('section');
      s.className = 'paper home3-extra';
      s.textContent = 'Extra';
      return s;
    } });
    return window.Home.refresh();
  });
  await expect(window.locator('.home3-extra')).toHaveCount(1);
  await window.locator('#home-layout-edit').click();
  expect(await rowNames(window)).toContain('Extra card');
});
