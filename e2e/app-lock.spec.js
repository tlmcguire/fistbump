const { test, expect } = require('./fixtures');

// Optional password protection. The lock is on until the right password is given.
test('app lock: turn on in Settings, locks on reload, wrong password refused, right one opens', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('data'));
  const card = window.locator('#app-lock-settings');
  await card.getByLabel('New password').fill('correct horse');
  await card.getByLabel('Repeat password').fill('different one');
  await card.getByRole('button', { name: 'Turn on app lock' }).click();
  await expect(card.locator('.setting-status')).toContainText('do not match');
  await card.getByLabel('Repeat password').fill('correct horse');
  await card.getByRole('button', { name: 'Turn on app lock' }).click();
  await expect(card).toContainText('App lock is on');

  // Lock now reloads into the lock screen; data calls are refused behind it
  await card.getByRole('button', { name: 'Lock now' }).click();
  const screen = window.locator('#lock-screen');
  await expect(screen).toBeVisible();
  const refused = await window.evaluate(async () => { try { await window.FistBumpAPI.jobs.list(''); return 'open'; } catch (e) { return e.code; } });
  expect(refused).toBe('locked');

  await screen.getByLabel('Password').fill('not it');
  await screen.getByRole('button', { name: 'Unlock' }).click();
  await expect(screen.locator('.lock-say')).toContainText('not right');

  await screen.getByLabel('Password').fill('correct horse');
  await screen.getByRole('button', { name: 'Unlock' }).click();
  await expect(window.locator('#lock-screen')).toHaveCount(0);
  const open = await window.evaluate(async () => Array.isArray(await window.FistBumpAPI.jobs.list('')));
  expect(open).toBe(true);

  // turn it off again: the password is asked for
  await window.evaluate(() => window.App.openSettings('data'));
  await card.getByLabel('Current password').fill('correct horse');
  await card.getByRole('button', { name: 'Turn off app lock' }).click();
  await expect(card).toContainText('Password protection');
});
