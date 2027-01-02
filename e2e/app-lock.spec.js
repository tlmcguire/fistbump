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
  // Unlocking reloads the page: the lock screen is gone before the app's scripts have run again.
  await window.waitForFunction(() => window.FistBumpAPI?.jobs && window.App?.openSettings);
  const open = await window.evaluate(async () => Array.isArray(await window.FistBumpAPI.jobs.list('')));
  expect(open).toBe(true);

  // turn it off again: the password is asked for a second time, in its own field
  await window.evaluate(() => window.App.openSettings('data'));
  await card.getByRole('button', { name: 'Turn off app lock' }).click();
  await expect(card.locator('.setting-status')).toContainText('again');
  await card.getByLabel('Enter your password again').fill('correct horse');
  await card.getByRole('button', { name: 'Turn off app lock' }).click();
  await expect(card).toContainText('Password protection');
});

test('app lock: the Settings card says when it cannot load, and Try again recovers', async ({ window }) => {
  await window.addInitScript(() => {
    let real;
    Object.defineProperty(window, 'AppLockTestFail', { value: { on: true } });
    Object.defineProperty(window, 'FistBumpAPI', {
      configurable: true,
      get: () => real,
      set: (value) => {
        real = value;
        let lock;
        Object.defineProperty(real, 'lock', {
          configurable: true,
          get: () => lock,
          set: (group) => {
            lock = { ...group, status: () => (window.AppLockTestFail.on ? Promise.reject(new Error('down')) : group.status()) };
          },
        });
      },
    });
  });
  await window.reload();
  await window.evaluate(() => window.App.openSettings('data'));
  const card = window.locator('#app-lock-settings');
  await expect(card).toContainText('Could not load the app lock settings.');
  await window.evaluate(() => { window.AppLockTestFail.on = false; });
  await card.getByRole('button', { name: 'Try again' }).click();
  await expect(card).toContainText('Password protection');
});

test('app lock: a forgotten password is recovered with the saved code, which then rotates', async ({ window }) => {
  await window.evaluate(() => window.App.openSettings('data'));
  const card = window.locator('#app-lock-settings');
  await card.getByLabel('New password').fill('first password');
  await card.getByLabel('Repeat password').fill('first password');
  await card.getByRole('button', { name: 'Turn on app lock' }).click();
  await expect(card).toContainText('App lock is on');

  // the recovery code is handed out once, in the panel; save it and move on
  await expect(card.locator('#lock-recovery-code')).toContainText(/^[0-9a-f]{8}-[0-9a-f]{8}-[0-9a-f]{8}-[0-9a-f]{8}$/);
  const code = (await card.locator('#lock-recovery-code').textContent()).trim();
  await card.getByRole('button', { name: 'I saved it' }).click();
  await expect(card.locator('#lock-recovery-code')).toHaveCount(0);

  // lock, forget the password, and recover with the code
  await card.getByRole('button', { name: 'Lock now' }).click();
  const screen = window.locator('#lock-screen');
  await expect(screen).toBeVisible();
  await screen.getByRole('button', { name: 'Forgot password?' }).click();
  await screen.getByLabel('Recovery code').fill('wrong code');
  await screen.getByLabel('New password', { exact: true }).fill('second password');
  await screen.getByLabel('Repeat new password').fill('second password');
  await screen.getByRole('button', { name: 'Recover and unlock' }).click();
  await expect(screen.locator('.lock-say')).toContainText('not right');

  await screen.getByLabel('Recovery code').fill(code);
  await screen.getByRole('button', { name: 'Recover and unlock' }).click();
  // the rotated code is shown once, and "I saved it" reopens the app
  await expect(screen.locator('#lock-recovery-code')).toContainText(/^[0-9a-f]{8}-[0-9a-f]{8}-[0-9a-f]{8}-[0-9a-f]{8}$/);
  const rotated = (await screen.locator('#lock-recovery-code').textContent()).trim();
  expect(rotated).not.toBe(code);
  await screen.getByRole('button', { name: 'I saved it' }).click();
  await expect(window.locator('#lock-screen')).toHaveCount(0);

  // the new password opens it (wait for the reload to finish re-registering the lock script)
  await window.waitForFunction(() => window.AppLock && window.FistBumpAPI?.lock);
  await window.evaluate(() => window.AppLock.lockNow());
  await expect(window.locator('#lock-screen')).toBeVisible();
  await window.locator('#lock-password').fill('second password');
  await window.locator('#lock-screen').getByRole('button', { name: 'Unlock' }).click();
  await expect(window.locator('#lock-screen')).toHaveCount(0);
});
