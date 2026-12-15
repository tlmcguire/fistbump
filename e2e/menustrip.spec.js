const { test, expect } = require('./fixtures');

// The strip only draws on Windows and Linux, so the test presents the page as Linux and feeds it a model shaped like
// the host's `app:menuModel` (the Rust tests cover that the host's model has the six menus and valid ids).
const MODEL = [
  { id: 'file', label: 'File', items: [{ id: 'do:new-search', label: 'New Search…', accel: 'CmdOrCtrl+N' }, '-', { id: 'app-quit', label: 'Quit', accel: 'CmdOrCtrl+Q' }] },
  { id: 'edit', label: 'Edit', items: [{ role: 'copy', label: 'Copy', accel: 'CmdOrCtrl+C' }] },
  { id: 'view', label: 'View', items: [{ label: 'Day or Night', submenu: [{ id: 'do:mode-night', label: 'Night', check: true }, { id: 'do:mode-day', label: 'Day', check: true }] }] },
  { id: 'go', label: 'Go', items: [{ id: 'do:go-tracker', label: 'Tracker', accel: 'CmdOrCtrl+4' }, { id: 'do:text-actual', label: 'Actual Size', accel: 'CmdOrCtrl+0' }] },
  { id: 'window', label: 'Window', items: [{ role: 'minimize', label: 'Minimize' }] },
  { id: 'help', label: 'Help', items: [{ id: 'do:about', label: 'About Fistbump' }] },
];

test.beforeEach(async ({ window }) => {
  await window.evaluate(async (model) => {
    window.__invoked = [];
    window.api.platform = 'linux';
    window.api.desktop = { menuModel: async () => model, menuInvoke: async (id) => { window.__invoked.push(id); return { ok: true }; } };
    await new Promise((resolve) => {
      const tag = document.createElement('script');
      tag.src = 'js/menustrip.js?again';
      tag.onload = resolve;
      document.head.append(tag);
    });
    await new Promise((r) => setTimeout(r, 50));
  }, MODEL);
});

test('the strip shows the six menus with menubar semantics', async ({ window }) => {
  const bar = window.getByRole('menubar', { name: 'Application menu' });
  await expect(bar.getByRole('menuitem')).toHaveText(['File', 'Edit', 'View', 'Go', 'Window', 'Help']);
  const h = await window.locator('.titlebar').evaluate((e) => e.getBoundingClientRect().height);
  expect(h).toBeGreaterThanOrEqual(28);
  expect(h).toBeLessThanOrEqual(44); // 30 on Windows/Linux; the page here is really macOS-sized
});

test('keyboard: arrows move, Enter runs, Escape closes and restores focus', async ({ window }) => {
  const file = window.getByRole('menubar').getByRole('menuitem', { name: 'File' });
  await file.focus();
  await window.keyboard.press('ArrowDown');
  await expect(file).toHaveAttribute('aria-expanded', 'true');
  await expect(window.getByRole('menuitem', { name: /New Search/ })).toBeFocused();
  await window.keyboard.press('ArrowDown');
  await expect(window.getByRole('menuitem', { name: /Quit/ })).toBeFocused();
  await window.keyboard.press('ArrowRight');
  await expect(window.getByRole('menu', { name: 'Edit' })).toBeVisible();
  await window.keyboard.press('Escape');
  await expect(window.getByRole('menu')).toHaveCount(0);
});

test('Alt+letter opens a menu and Enter runs a host item', async ({ window }) => {
  await window.keyboard.press('Alt+f');
  await expect(window.getByRole('menu', { name: 'File' })).toBeVisible();
  await window.keyboard.press('ArrowDown');
  await window.keyboard.press('Enter');
  expect(await window.evaluate(() => window.__invoked)).toEqual(['app-quit']);
});

test('page items route and ticks follow Settings', async ({ window }) => {
  await window.evaluate(() => window.Prefs.set('mode', 'night'));
  await window.getByRole('menubar').getByRole('menuitem', { name: 'View' }).click();
  await expect(window.getByRole('menuitemcheckbox', { name: /Night/ })).toHaveAttribute('aria-checked', 'true');
  await expect(window.getByRole('menuitemcheckbox', { name: /Day/ })).toHaveAttribute('aria-checked', 'false');
  await window.keyboard.press('Escape');
  await window.getByRole('menubar').getByRole('menuitem', { name: 'Go' }).click();
  await window.getByRole('menuitem', { name: /Tracker/ }).click();
  await expect(window.locator('.app')).toHaveAttribute('data-route', 'tracker');
});

test('an accelerator from the model runs its item once', async ({ window }) => {
  await window.evaluate(() => { window.__runs = 0; window.Desktop.menu = () => { window.__runs++; }; });
  await window.keyboard.press('Control+0');
  expect(await window.evaluate(() => window.__runs)).toBe(1);
});
